package remoteusers

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	accountsstore "github.com/aazam476/nexus-chat/apps/server/internal/accounts/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/federation"
	"github.com/aazam476/nexus-chat/apps/server/internal/social"
)

// recordingHome answers every request the same way and keeps what it got.
type recordingHome struct {
	*home
	got    []federation.Request
	status int
	body   string
}

func (h *recordingHome) Do(ctx context.Context, domain string, request federation.Request) (*http.Response, error) {
	if request.Method == http.MethodGet {
		return h.home.Do(ctx, domain, request)
	}
	h.got = append(h.got, request)
	if h.down {
		return nil, federation.ErrUnreachable
	}
	return &http.Response{StatusCode: h.status, Body: io.NopCloser(strings.NewReader(h.body))}, nil
}

func relationshipsFixture(t *testing.T) (*fixture, *recordingHome, uuid.UUID, uuid.UUID) {
	t.Helper()
	f := newFixture(t)
	recording := &recordingHome{home: f.home, status: http.StatusOK, body: `{"relationship":"outgoing"}`}
	f.service = NewService(f.store, recording, f.clock)
	grace := uuid.New()
	require.NoError(t, f.store.InsertUser(t.Context(), accountsstore.InsertUserParams{
		ID: grace, Username: "grace", DisplayName: "Grace", Email: "grace@example.com", CreatedAt: f.clock.now,
	}))
	ada, err := f.service.Peers().Find(t.Context(), "home.example", "ada")
	require.NoError(t, err)
	return f, recording, grace, ada
}

func TestPeersTellTheOtherUsersHome(t *testing.T) {
	f, recording, grace, ada := relationshipsFixture(t)

	told, err := f.service.Peers().Tell(t.Context(), grace, ada, social.ActionRequest)
	require.NoError(t, err)
	assert.Equal(t, social.Told{Remote: true, Relationship: social.RelationshipOutgoing}, told)
	require.Len(t, recording.got, 1)
	assert.Equal(t, "/users/ada/relationship", recording.got[0].Path)
	assert.Equal(t, "grace", recording.got[0].Actor)
	assert.JSONEq(t, `{"action":"request"}`, string(recording.got[0].Body))

	told, err = f.service.Peers().Tell(t.Context(), ada, grace, social.ActionAccept)
	require.NoError(t, err)
	assert.False(t, told.Remote, "nothing is sent for this instance's own users")
	_, err = f.service.Peers().Tell(t.Context(), ada, ada, social.ActionAccept)
	require.ErrorIs(t, err, errRemoteActor, "a remote account cannot act towards another instance")
	assert.Len(t, recording.got, 1)
}

func TestPeersReadTheirRefusals(t *testing.T) {
	f, recording, grace, ada := relationshipsFixture(t)
	for body, want := range map[string]error{
		`{"code":"not_allowed"}`:       social.ErrNotAllowed,
		`{"code":"already_friends"}`:   social.ErrAlreadyFriends,
		`{"code":"already_requested"}`: social.ErrAlreadyRequested,
		`{"code":"not_found"}`:         social.ErrNotFound,
		`{"code":"rate_limited"}`:      social.ErrRateLimited,
		`{"code":"something_else"}`:    social.ErrPeerUnreachable,
		`not json`:                     social.ErrPeerUnreachable,
	} {
		recording.status, recording.body = http.StatusForbidden, body
		_, err := f.service.Peers().Tell(t.Context(), grace, ada, social.ActionRequest)
		require.ErrorIs(t, err, want, body)
	}
	recording.status, recording.body = http.StatusInternalServerError, `{"code":"not_allowed"}`
	_, err := f.service.Peers().Tell(t.Context(), grace, ada, social.ActionRequest)
	require.ErrorIs(t, err, social.ErrPeerUnreachable, "a failure is not a refusal")
	recording.down = true
	_, err = f.service.Peers().Tell(t.Context(), grace, ada, social.ActionRequest)
	require.ErrorIs(t, err, social.ErrPeerUnreachable)
}

func TestPeersFindOtherInstancesUsers(t *testing.T) {
	f, recording, _, _ := relationshipsFixture(t)
	_, err := f.service.Peers().Find(t.Context(), "home.example", "nobody")
	require.ErrorIs(t, err, social.ErrUserNotFound)
	recording.down = true
	_, err = f.service.Peers().Find(t.Context(), "elsewhere.example", "ada")
	require.ErrorIs(t, err, social.ErrPeerUnreachable)
}

func TestPeersAskTheOtherUsersHomeAboutADM(t *testing.T) {
	f, recording, grace, ada := relationshipsFixture(t)
	recording.status, recording.body = http.StatusNoContent, ``

	remote, err := f.service.Peers().MayMessage(t.Context(), grace, ada)
	require.NoError(t, err)
	assert.True(t, remote)
	require.Len(t, recording.got, 1)
	assert.Equal(t, "/users/ada/direct-messages", recording.got[0].Path)
	assert.Equal(t, "grace", recording.got[0].Actor)

	for body, want := range map[string]error{
		`{"code":"not_allowed"}`:    social.ErrNotAllowed,
		`{"code":"user_not_found"}`: social.ErrNotAllowed,
		`{"code":"internal_error"}`: social.ErrPeerUnreachable,
		`nonsense`:                  social.ErrPeerUnreachable,
	} {
		recording.status, recording.body = http.StatusForbidden, body
		_, err := f.service.Peers().MayMessage(t.Context(), grace, ada)
		require.ErrorIs(t, err, want, body)
	}
	recording.status, recording.body = http.StatusBadGateway, `{"code":"not_allowed"}`
	_, err = f.service.Peers().MayMessage(t.Context(), grace, ada)
	require.ErrorIs(t, err, social.ErrPeerUnreachable)
	recording.down = true
	_, err = f.service.Peers().MayMessage(t.Context(), grace, ada)
	require.ErrorIs(t, err, social.ErrPeerUnreachable)

	remote, err = f.service.Peers().MayMessage(t.Context(), ada, grace)
	require.NoError(t, err)
	assert.False(t, remote, "nothing is asked about this instance's own users")
}
