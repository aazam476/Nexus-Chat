package federationevents

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"

	"github.com/aazam476/nexus-chat/apps/server/internal/federation"
	"github.com/aazam476/nexus-chat/apps/server/internal/federationevents/store"
)

// deliver drops expired events, then sends what is waiting for every
// instance that is not backing off.
func (outbox *Outbox) deliver(ctx context.Context) {
	if _, err := outbox.store.DropExpired(ctx, outbox.clock.Now().Add(-keepFor)); err != nil {
		outbox.logger.ErrorContext(ctx, "dropping expired federated events", slog.Any("error", err))
	}
	domains, err := outbox.store.PendingDomains(ctx)
	if err != nil {
		outbox.logger.ErrorContext(ctx, "listing federated events", slog.Any("error", err))
		return
	}
	for _, domain := range domains {
		if outbox.clock.Now().Before(outbox.backoff[domain].next) {
			continue
		}
		if err := outbox.deliverTo(ctx, domain); err != nil {
			outbox.failed(ctx, domain, err)
			continue
		}
		delete(outbox.backoff, domain)
	}
}

// deliverTo sends one instance its oldest waiting batch.
func (outbox *Outbox) deliverTo(ctx context.Context, domain string) error {
	rows, err := outbox.store.PendingEvents(ctx, store.PendingEventsParams{Domain: domain, RowLimit: batchSize})
	if err != nil || len(rows) == 0 {
		return err
	}
	batch := Batch{Events: make([]Event, 0, len(rows))}
	for _, row := range rows {
		batch.Events = append(batch.Events, Event{ID: row.ID, Users: row.Usernames, Type: row.EventType, Data: row.Data})
	}
	body, err := json.Marshal(batch)
	if err != nil {
		return fmt.Errorf("encoding events for %s: %w", domain, err)
	}
	last := rows[len(rows)-1].ID
	response, err := outbox.sender.Do(ctx, domain, federation.Request{
		Method: http.MethodPost, Path: "/events", Body: body, ID: fmt.Sprintf("events-%d-%d", rows[0].ID, last),
	})
	if err != nil {
		return err
	}
	_ = response.Body.Close()
	if response.StatusCode/100 != 2 {
		return fmt.Errorf("%s answered %d", domain, response.StatusCode)
	}
	return outbox.store.DeleteDelivered(ctx, store.DeleteDeliveredParams{Domain: domain, LastID: last})
}

// failed backs off from domain: a second after the first failure,
// doubling up to an hour.
func (outbox *Outbox) failed(ctx context.Context, domain string, err error) {
	state := outbox.backoff[domain]
	wait := firstBackoff << min(state.failures, 12)
	state.failures++
	state.next = outbox.clock.Now().Add(min(wait, lastBackoff))
	outbox.backoff[domain] = state
	outbox.logger.WarnContext(ctx, "delivering federated events failed",
		slog.String("domain", domain), slog.Int("failures", state.failures), slog.Any("error", err))
}
