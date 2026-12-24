package federationapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"

	"github.com/google/uuid"

	"github.com/aazam476/nexus-chat/apps/server/internal/federationevents"
	eventsstore "github.com/aazam476/nexus-chat/apps/server/internal/federationevents/store"
)

// Limits on what one POST /events may carry.
const (
	maximumEvents    = 500
	maximumEventBody = 4 << 20
)

// Recipients finds the local users an instance's events may reach.
type Recipients interface {
	LocalRecipients(ctx context.Context, arg eventsstore.LocalRecipientsParams) ([]eventsstore.LocalRecipientsRow, error)
}

// Events hands events from another instance to local users' devices.
type Events interface {
	DeliverFederated(userIDs []uuid.UUID, origin, eventType string, data json.RawMessage)
}

// events answers POST /events: another instance's live events for this
// instance's users. Each reaches only the named users who use servers
// there, so an instance cannot send events to anyone else here.
func (handler *Handler) events(writer http.ResponseWriter, request *http.Request) {
	caller := callerOf(request)
	var batch federationevents.Batch
	err := json.NewDecoder(io.LimitReader(request.Body, maximumEventBody)).Decode(&batch)
	if caller.Actor != "" || err != nil || len(batch.Events) > maximumEvents {
		writeError(writer, http.StatusBadRequest, "bad_events", "Send at most 500 events, as an instance.")
		return
	}
	for _, event := range batch.Events {
		recipients, err := handler.dependencies.Recipients.LocalRecipients(request.Context(), eventsstore.LocalRecipientsParams{
			Domain: caller.Domain, Usernames: event.Users,
		})
		if err != nil {
			handler.fail(writer, request, err)
			return
		}
		ids := make([]uuid.UUID, 0, len(recipients))
		for _, recipient := range recipients {
			ids = append(ids, recipient.ID)
		}
		if len(ids) > 0 && event.Type != "" && json.Valid(event.Data) {
			handler.dependencies.Events.DeliverFederated(ids, caller.Domain, event.Type, event.Data)
		}
	}
	writer.WriteHeader(http.StatusNoContent)
}
