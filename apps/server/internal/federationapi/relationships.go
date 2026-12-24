package federationapi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/google/uuid"

	"github.com/aazam476/nexus-chat/apps/server/internal/social"
)

// maximumRelationshipBody is the largest body POST /users/{name}/relationship reads.
const maximumRelationshipBody = 1 << 10

// Relationships applies what another instance's user did towards one of
// this instance's users; *social.Service is one.
type Relationships interface {
	Apply(ctx context.Context, me, other uuid.UUID, action string) (string, error)
}

// relationshipAnswer is a social error as the federation API answers it.
type relationshipAnswer struct {
	status        int
	code, message string
}

// relationshipAnswers are the answers to what Apply refused.
var relationshipAnswers = map[error]relationshipAnswer{ //nolint:gochecknoglobals // constant lookup table
	social.ErrUnknownAction:    {http.StatusBadRequest, "bad_relationship", "Send one of request, accept, delete, remove, block or unblock."},
	social.ErrNotFound:         {http.StatusNotFound, "not_found", "There is no such request or friendship."},
	social.ErrUserNotFound:     {http.StatusNotFound, "user_not_found", "There is no such user here."},
	social.ErrAlreadyFriends:   {http.StatusConflict, "already_friends", "They are already friends."},
	social.ErrAlreadyRequested: {http.StatusConflict, "already_requested", "The request was already sent."},
	social.ErrSelf:             {http.StatusUnprocessableEntity, "cannot_befriend_self", "That is the same user."},
	social.ErrNotAllowed:       {http.StatusForbidden, "not_allowed", "The user does not accept this from your user."},
	social.ErrRateLimited:      {http.StatusTooManyRequests, "rate_limited", "Too many friend requests; wait a minute."},
}

// relationship answers POST /users/{name}/relationship: another
// instance's user sent one of this instance's users a friend request,
// accepted, declined or cancelled one, ended a friendship, or blocked or
// unblocked them. It is applied here as that user's remote account, under
// this instance's user's privacy settings, and the answer is the remote
// account's relationship with them afterwards.
func (handler *Handler) relationship(writer http.ResponseWriter, request *http.Request) {
	caller := callerOf(request)
	var body struct {
		Action string `json:"action"`
	}
	if caller.Actor == "" || json.NewDecoder(io.LimitReader(request.Body, maximumRelationshipBody)).Decode(&body) != nil {
		writeError(writer, http.StatusBadRequest, "bad_relationship", "A user sends an action.")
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
	relationship, err := handler.dependencies.Relationships.Apply(request.Context(), account, user.ID, body.Action)
	if err != nil {
		handler.refuseRelationship(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, map[string]string{"relationship": relationship})
}

// refuseRelationship answers what Apply refused.
func (handler *Handler) refuseRelationship(writer http.ResponseWriter, request *http.Request, err error) {
	for refusal, answer := range relationshipAnswers {
		if errors.Is(err, refusal) {
			writeError(writer, answer.status, answer.code, answer.message)
			return
		}
	}
	handler.fail(writer, request, err)
}
