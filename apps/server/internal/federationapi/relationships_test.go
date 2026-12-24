package federationapi

import (
	"context"
	"encoding/json"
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
	"github.com/aazam476/nexus-chat/apps/server/internal/remoteusers"
	"github.com/aazam476/nexus-chat/apps/server/internal/social"
)

type applied struct {
	me, other uuid.UUID
	action    string
}

type socialGraph struct {
	got []applied
	err error
}

func (graph *socialGraph) Apply(_ context.Context, me, other uuid.UUID, action string) (string, error) {
	graph.got = append(graph.got, applied{me: me, other: other, action: action})
	return social.RelationshipOutgoing, graph.err
}

func relationshipHandler(caller federation.Caller, remote *accounts) (*Handler, *socialGraph, uuid.UUID) {
	ada, graph := uuid.New(), &socialGraph{}
	return NewHandler(Dependencies{
		Verifier: actor{caller: caller}, Remote: remote, Relationships: graph, Logger: slog.New(slog.DiscardHandler),
		Users: users{"ada": {ID: ada, Username: "ada"}},
	}, http.NotFoundHandler()), graph, ada
}

func postRelationship(handler *Handler, name, body string) (int, map[string]string) {
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(context.Background(), http.MethodPost,
		Prefix+"/users/"+name+"/relationship", strings.NewReader(body)))
	var answer map[string]string
	_ = json.Unmarshal(recorder.Body.Bytes(), &answer)
	return recorder.Code, answer
}

func TestAnotherInstancesUserActsAsTheirAccountHere(t *testing.T) {
	remote := &accounts{id: uuid.New()}
	handler, graph, ada := relationshipHandler(federation.Caller{Domain: "other.example", Actor: "grace"}, remote)

	status, answer := postRelationship(handler, "ada", `{"action":"request"}`)

	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, social.RelationshipOutgoing, answer["relationship"])
	assert.Equal(t, []applied{{me: remote.id, other: ada, action: "request"}}, graph.got)
	assert.Equal(t, []string{"grace@other.example"}, remote.got)
}

func TestRelationshipRequestsThatCannotBeApplied(t *testing.T) {
	remote := &accounts{id: uuid.New()}
	handler, instanceGraph, _ := relationshipHandler(federation.Caller{Domain: "other.example"}, remote)
	status, _ := postRelationship(handler, "ada", `{"action":"request"}`)
	assert.Equal(t, http.StatusBadRequest, status, "only a user has relationships")
	assert.Empty(t, instanceGraph.got)

	handler, graph, _ := relationshipHandler(federation.Caller{Domain: "other.example", Actor: "grace"}, remote)
	status, _ = postRelationship(handler, "ada", `{`)
	assert.Equal(t, http.StatusBadRequest, status)
	status, answer := postRelationship(handler, "nobody", `{"action":"request"}`)
	assert.Equal(t, http.StatusNotFound, status)
	assert.Equal(t, "user_not_found", answer["code"])
	remote.err = remoteusers.ErrHomeFailed
	status, _ = postRelationship(handler, "ada", `{"action":"request"}`)
	assert.Equal(t, http.StatusBadGateway, status)
	assert.Empty(t, graph.got)
}

func TestRefusedRelationshipsAnswerTheirReason(t *testing.T) {
	handler, graph, _ := relationshipHandler(federation.Caller{Domain: "other.example", Actor: "grace"}, &accounts{id: uuid.New()})
	for refusal, want := range map[error]struct {
		status int
		code   string
	}{
		social.ErrNotAllowed:        {http.StatusForbidden, "not_allowed"},
		social.ErrAlreadyFriends:    {http.StatusConflict, "already_friends"},
		social.ErrAlreadyRequested:  {http.StatusConflict, "already_requested"},
		social.ErrNotFound:          {http.StatusNotFound, "not_found"},
		social.ErrUnknownAction:     {http.StatusBadRequest, "bad_relationship"},
		social.ErrRateLimited:       {http.StatusTooManyRequests, "rate_limited"},
		social.ErrSelf:              {http.StatusUnprocessableEntity, "cannot_befriend_self"},
		errors.New("database down"): {http.StatusInternalServerError, "internal_error"},
	} {
		graph.err = refusal
		status, answer := postRelationship(handler, "ada", `{"action":"request"}`)
		assert.Equal(t, want.status, status, refusal.Error())
		assert.Equal(t, want.code, answer["code"], refusal.Error())
	}
}

func TestRemoteAccountsHaveNoRelationshipsToBeToldOf(t *testing.T) {
	remote := &accounts{id: uuid.New()}
	ada, graph := uuid.New(), &socialGraph{}
	home := "third.example"
	handler := NewHandler(Dependencies{
		Verifier: actor{caller: federation.Caller{Domain: "other.example", Actor: "grace"}}, Remote: remote, Relationships: graph,
		Logger: slog.New(slog.DiscardHandler), Users: users{"bob@third.example": {ID: ada, Username: "bob@third.example", HomeDomain: &home}},
	}, http.NotFoundHandler())
	status, _ := postRelationship(handler, "bob@third.example", `{"action":"request"}`)
	assert.Equal(t, http.StatusNotFound, status, "only this instance's own users")
	require.Empty(t, graph.got)
}
