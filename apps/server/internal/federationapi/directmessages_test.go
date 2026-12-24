package federationapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aazam476/nexus-chat/apps/server/internal/federation"
	eventsstore "github.com/aazam476/nexus-chat/apps/server/internal/federationevents/store"
)

type dmPolicy struct {
	allowed bool
	err     error
	asked   [][2]uuid.UUID
}

func (policy *dmPolicy) CanDirectMessage(_ context.Context, sender, recipient uuid.UUID) (bool, error) {
	policy.asked = append(policy.asked, [2]uuid.UUID{sender, recipient})
	return policy.allowed, policy.err
}

type followings struct {
	got []eventsstore.RecordUserInstanceParams
	err error
}

func (f *followings) RecordUserInstance(_ context.Context, arg eventsstore.RecordUserInstanceParams) error {
	f.got = append(f.got, arg)
	return f.err
}

type notice struct {
	users []uuid.UUID
	kind  string
	data  any
}

type noticeBoard struct{ got []notice }

func (board *noticeBoard) SendToUsers(userIDs []uuid.UUID, eventType string, data any) {
	board.got = append(board.got, notice{users: userIDs, kind: eventType, data: data})
}

type dmFixture struct {
	handler *Handler
	policy  *dmPolicy
	follows *followings
	board   *noticeBoard
	remote  *accounts
	ada     uuid.UUID
}

func newDMFixture(caller federation.Caller) *dmFixture {
	f := &dmFixture{policy: &dmPolicy{allowed: true}, follows: &followings{}, board: &noticeBoard{}, remote: &accounts{id: uuid.New()}, ada: uuid.New()}
	f.handler = NewHandler(Dependencies{
		Verifier: actor{caller: caller}, Remote: f.remote, Users: users{"ada": {ID: f.ada, Username: "ada"}},
		DirectMessages: f.policy, Followers: f.follows, Notices: f.board, Logger: slog.New(slog.DiscardHandler),
	}, http.NotFoundHandler())
	return f
}

func (f *dmFixture) ask(name string) int {
	recorder := httptest.NewRecorder()
	f.handler.ServeHTTP(recorder, httptest.NewRequestWithContext(context.Background(), http.MethodPost,
		Prefix+"/users/"+name+"/direct-messages", strings.NewReader(`{}`)))
	return recorder.Code
}

func TestAnAllowedDMMakesTheUserFollowTheHostingInstance(t *testing.T) {
	f := newDMFixture(federation.Caller{Domain: "other.example", Actor: "grace"})

	assert.Equal(t, http.StatusNoContent, f.ask("ada"))
	assert.Equal(t, [][2]uuid.UUID{{f.remote.id, f.ada}}, f.policy.asked, "decided as grace's account here")
	require.Len(t, f.follows.got, 1)
	assert.Equal(t, f.ada, f.follows.got[0].UserID)
	assert.Equal(t, "other.example", f.follows.got[0].Domain)
	require.Len(t, f.board.got, 1)
	assert.Equal(t, "instances_update", f.board.got[0].kind)
	assert.Equal(t, map[string]string{"domain": "other.example"}, f.board.got[0].data)
}

func TestARefusedDMChangesNothing(t *testing.T) {
	f := newDMFixture(federation.Caller{Domain: "other.example", Actor: "grace"})
	f.policy.allowed = false
	assert.Equal(t, http.StatusForbidden, f.ask("ada"))
	assert.Equal(t, http.StatusNotFound, f.ask("nobody"))
	assert.Empty(t, f.follows.got)
	assert.Empty(t, f.board.got)

	f.policy.err = errors.New("database down")
	assert.Equal(t, http.StatusInternalServerError, f.ask("ada"))
	f.policy.err, f.policy.allowed, f.follows.err = nil, true, errors.New("database down")
	assert.Equal(t, http.StatusInternalServerError, f.ask("ada"))
	assert.Empty(t, f.board.got)

	f.remote.err = errors.New("database down")
	assert.Equal(t, http.StatusInternalServerError, f.ask("ada"))

	instance := newDMFixture(federation.Caller{Domain: "other.example"})
	assert.Equal(t, http.StatusBadRequest, instance.ask("ada"), "only a user starts a DM")
}
