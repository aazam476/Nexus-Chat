package federationevents

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/aazam476/nexus-chat/apps/server/internal/federation"
	"github.com/aazam476/nexus-chat/apps/server/internal/federationevents/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/clock"
)

// Delivery limits (protocol §8).
const (
	keepFor      = 72 * time.Hour
	firstBackoff = time.Second
	lastBackoff  = time.Hour
	batchSize    = 100
	queueSize    = 1024
	tick         = time.Second
)

// Store is the outbox's database.
type Store interface {
	QueueEvent(ctx context.Context, arg store.QueueEventParams) error
	PendingDomains(ctx context.Context) ([]string, error)
	PendingEvents(ctx context.Context, arg store.PendingEventsParams) ([]store.PendingEventsRow, error)
	DeleteDelivered(ctx context.Context, arg store.DeleteDeliveredParams) error
	DropExpired(ctx context.Context, before time.Time) (int64, error)
	RemoteHomes(ctx context.Context, ids []uuid.UUID) ([]store.RemoteHomesRow, error)
}

// Sender sends signed requests to other instances; *federation.Client is one.
type Sender interface {
	Do(ctx context.Context, domain string, request federation.Request) (*http.Response, error)
}

// Event is one event on the wire of POST /events.
type Event struct {
	ID    int64           `json:"id"`
	Users []string        `json:"users"`
	Type  string          `json:"type"`
	Data  json.RawMessage `json:"data"`
}

// Batch is the body of POST /events.
type Batch struct {
	Events []Event `json:"events"`
}

type queued struct {
	userIDs   []uuid.UUID
	eventType string
	data      []byte
	at        time.Time
}

type home struct {
	domain string
	name   string
}

type backoff struct {
	failures int
	next     time.Time
}

// Outbox queues and delivers events for other instances' users.
type Outbox struct {
	store  Store
	sender Sender
	clock  clock.Clock
	logger *slog.Logger
	queue  chan queued
	mutex  sync.Mutex
	// homes caches where users live; nil marks this instance's own.
	homes   map[uuid.UUID]*home
	backoff map[string]backoff
}

// NewOutbox returns an outbox; Run delivers what it queues.
func NewOutbox(outboxStore Store, sender Sender, now clock.Clock, logger *slog.Logger) *Outbox {
	return &Outbox{
		store: outboxStore, sender: sender, clock: now, logger: logger, queue: make(chan queued, queueSize),
		homes: map[uuid.UUID]*home{}, backoff: map[string]backoff{},
	}
}

// Forward queues an event for those of userIDs who live on other
// instances. It never blocks: the hub calls it while sending events. When
// the queue is full the event is dropped, and the devices resync.
func (outbox *Outbox) Forward(userIDs []uuid.UUID, eventType string, data any) {
	encoded, err := json.Marshal(data)
	if err != nil {
		outbox.logger.Error("encoding a federated event", slog.String("type", eventType), slog.Any("error", err))
		return
	}
	select {
	case outbox.queue <- queued{userIDs: userIDs, eventType: eventType, data: encoded, at: outbox.clock.Now()}:
	default:
		outbox.logger.Warn("the federation outbox is full; an event was dropped", slog.String("type", eventType))
	}
}

// Run stores queued events and delivers stored ones until ctx ends.
func (outbox *Outbox) Run(ctx context.Context) {
	ticker := time.NewTicker(tick)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case event := <-outbox.queue:
			outbox.store1(ctx, event)
		case <-ticker.C:
			outbox.deliver(ctx)
		}
	}
}

// store1 writes one queued event to the outbox, once per destination.
func (outbox *Outbox) store1(ctx context.Context, event queued) {
	byDomain, err := outbox.remoteUsers(ctx, event.userIDs)
	if err != nil {
		outbox.logger.ErrorContext(ctx, "finding remote users", slog.Any("error", err))
		return
	}
	for domain, names := range byDomain {
		err := outbox.store.QueueEvent(ctx, store.QueueEventParams{
			Domain: domain, Usernames: names, EventType: event.eventType, Data: event.data, CreatedAt: event.at,
		})
		if err != nil {
			outbox.logger.ErrorContext(ctx, "queueing a federated event", slog.String("domain", domain), slog.Any("error", err))
		}
	}
}

// remoteUsers groups the remote users among ids by home instance.
func (outbox *Outbox) remoteUsers(ctx context.Context, ids []uuid.UUID) (map[string][]string, error) {
	outbox.mutex.Lock()
	var unknown []uuid.UUID
	for _, id := range ids {
		if _, known := outbox.homes[id]; !known {
			unknown = append(unknown, id)
		}
	}
	outbox.mutex.Unlock()
	if len(unknown) > 0 {
		rows, err := outbox.store.RemoteHomes(ctx, unknown)
		if err != nil {
			return nil, err
		}
		outbox.remember(unknown, rows)
	}
	outbox.mutex.Lock()
	defer outbox.mutex.Unlock()
	byDomain := map[string][]string{}
	for _, id := range ids {
		if where := outbox.homes[id]; where != nil {
			byDomain[where.domain] = append(byDomain[where.domain], where.name)
		}
	}
	return byDomain, nil
}

// remember caches the homes found for ids; the rest are this instance's
// own users, which never become remote.
func (outbox *Outbox) remember(ids []uuid.UUID, rows []store.RemoteHomesRow) {
	outbox.mutex.Lock()
	defer outbox.mutex.Unlock()
	for _, id := range ids {
		outbox.homes[id] = nil
	}
	for _, row := range rows {
		outbox.homes[row.ID] = &home{domain: row.HomeDomain, name: row.Name}
	}
}
