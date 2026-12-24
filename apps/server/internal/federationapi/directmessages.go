package federationapi

import (
	"context"
	"net/http"
	"time"

	"github.com/google/uuid"

	eventsstore "github.com/aazam476/nexus-chat/apps/server/internal/federationevents/store"
)

// DirectMessages answers whether a user may start a DM with another;
// *social.Service is one.
type DirectMessages interface {
	CanDirectMessage(ctx context.Context, sender uuid.UUID, recipient uuid.UUID) (bool, error)
}

// Followers records which instances a local user takes part in, so their
// events reach the user and the user's devices open them.
type Followers interface {
	RecordUserInstance(ctx context.Context, arg eventsstore.RecordUserInstanceParams) error
}

// Notices tells a local user's devices something; the realtime hub is one.
type Notices interface {
	SendToUsers(userIDs []uuid.UUID, eventType string, data any)
}

// directMessage answers POST /users/{name}/direct-messages: may another
// instance's user start a DM with one of this instance's users, or add
// them to a group DM, hosted there? It is decided under this instance's
// user's privacy settings and blocks. When allowed, the user follows that
// instance from now on, so its events for the DM reach them, and their
// devices are told to open it.
func (handler *Handler) directMessage(writer http.ResponseWriter, request *http.Request) {
	caller := callerOf(request)
	if caller.Actor == "" {
		writeError(writer, http.StatusBadRequest, "bad_direct_message", "Only a user starts a DM.")
		return
	}
	user, ok := handler.localUser(writer, request)
	if !ok {
		return
	}
	account, ok := handler.remoteAccount(writer, request, caller)
	if !ok {
		return
	}
	allowed, err := handler.dependencies.DirectMessages.CanDirectMessage(request.Context(), account, user.ID)
	if err != nil {
		handler.fail(writer, request, err)
		return
	}
	if !allowed {
		writeError(writer, http.StatusForbidden, "not_allowed", "The user does not take DMs from your user.")
		return
	}
	if err := handler.dependencies.Followers.RecordUserInstance(request.Context(), eventsstore.RecordUserInstanceParams{
		UserID: user.ID, Domain: caller.Domain, Now: time.Now(),
	}); err != nil {
		handler.fail(writer, request, err)
		return
	}
	handler.dependencies.Notices.SendToUsers([]uuid.UUID{user.ID}, "instances_update", map[string]string{"domain": caller.Domain})
	writer.WriteHeader(http.StatusNoContent)
}
