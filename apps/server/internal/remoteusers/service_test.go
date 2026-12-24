package remoteusers

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	accountsstore "github.com/aazam476/nexus-chat/apps/server/internal/accounts/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/federation"
	"github.com/aazam476/nexus-chat/apps/server/internal/identities"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/database"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/databasetest"
)

type fixedClock struct{ now time.Time }

func (clock *fixedClock) Now() time.Time { return clock.now }

// home answers federation requests like a home instance would.
type home struct {
	answers  map[string]reply
	requests []string
	down     bool
}

type reply struct {
	status int
	body   string
}

func (h *home) Do(_ context.Context, domain string, request federation.Request) (*http.Response, error) {
	h.requests = append(h.requests, request.Method+" "+domain+request.Path)
	if h.down {
		return nil, federation.ErrUnreachable
	}
	answer, found := h.answers[request.Method+" "+request.Path]
	if !found {
		answer = reply{status: http.StatusNotFound, body: `{}`}
	}
	return &http.Response{StatusCode: answer.status, Body: io.NopCloser(strings.NewReader(answer.body))}, nil
}

type fixture struct {
	service *Service
	store   *accountsstore.Queries
	home    *home
	clock   *fixedClock
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	pool := databasetest.NewPool(t)
	require.NoError(t, database.Migrate(t.Context(), pool, slog.New(slog.DiscardHandler)))
	store := accountsstore.New(pool)
	f := &fixture{store: store, clock: &fixedClock{now: time.Now().UTC()}, home: &home{answers: map[string]reply{
		"GET /users/ada": {status: http.StatusOK, body: `{"username":"ada","display_name":"Ada Lovelace","bio":"Engines"}`},
	}}}
	f.service = NewService(store, f.home, f.clock)
	return f
}

func TestARemoteUserGetsAnAccountThatCannotSignIn(t *testing.T) {
	f := newFixture(t)

	id, err := f.service.Resolve(t.Context(), "home.example", "ada")
	require.NoError(t, err)

	user, err := f.store.GetUserByID(t.Context(), id)
	require.NoError(t, err)
	assert.Equal(t, "ada@home.example", user.Username)
	assert.Equal(t, "Ada Lovelace", user.DisplayName)
	assert.Equal(t, "Engines", user.Bio)
	assert.Nil(t, user.PasswordHash)
	assert.Equal(t, id.String()+"@remote.invalid", user.Email)
	_, err = f.store.GetUserByLogin(t.Context(), "ada@home.example")
	require.Error(t, err, "remote accounts never sign in")
	_, err = f.store.GetUserByEmail(t.Context(), user.Email)
	require.Error(t, err, "nor reset a password")

	where, remote, err := f.service.HomeOf(t.Context(), id)
	require.NoError(t, err)
	assert.True(t, remote)
	assert.Equal(t, Home{Domain: "home.example", Name: "ada"}, where)
}

func TestProfilesAreRefreshedDaily(t *testing.T) {
	f := newFixture(t)
	id, err := f.service.Resolve(t.Context(), "home.example", "ada")
	require.NoError(t, err)
	again, err := f.service.Resolve(t.Context(), "home.example", "ada")
	require.NoError(t, err)
	assert.Equal(t, id, again)
	assert.Len(t, f.home.requests, 1, "fresh profiles come from the database")

	f.clock.now = f.clock.now.Add(25 * time.Hour)
	f.home.answers["GET /users/ada"] = reply{status: http.StatusOK, body: `{"username":"ada","display_name":"","bio":""}`}
	refreshed, err := f.service.Resolve(t.Context(), "home.example", "ada")
	require.NoError(t, err)
	assert.Equal(t, id, refreshed)
	user, err := f.store.GetUserByID(t.Context(), id)
	require.NoError(t, err)
	assert.Equal(t, "ada", user.DisplayName, "an empty display name falls back to the username")

	f.clock.now = f.clock.now.Add(25 * time.Hour)
	f.home.down = true
	kept, err := f.service.Resolve(t.Context(), "home.example", "ada")
	require.NoError(t, err, "the old profile is kept while the home is down")
	assert.Equal(t, id, kept)
}

func TestUnknownAndUnreachableUsers(t *testing.T) {
	f := newFixture(t)
	_, err := f.service.Resolve(t.Context(), "home.example", "nobody")
	require.ErrorIs(t, err, ErrNotFound)
	f.home.down = true
	_, err = f.service.Resolve(t.Context(), "home.example", "ada")
	require.ErrorIs(t, err, ErrHomeFailed)
	f.home.down = false
	f.home.answers["GET /users/ada"] = reply{status: http.StatusBadGateway, body: ``}
	_, err = f.service.Resolve(t.Context(), "home.example", "ada")
	require.ErrorIs(t, err, ErrHomeFailed)
	f.home.answers["GET /users/ada"] = reply{status: http.StatusOK, body: `{`}
	_, err = f.service.Resolve(t.Context(), "home.example", "ada")
	require.ErrorIs(t, err, ErrHomeFailed)
}

func TestLongProfilesAreCut(t *testing.T) {
	f := newFixture(t)
	f.home.answers["GET /users/ada"] = reply{status: http.StatusOK, body: `{"display_name":"` + strings.Repeat("é", 40) + `","bio":"` + strings.Repeat("b", 600) + `"}`}
	id, err := f.service.Resolve(t.Context(), "home.example", "ada")
	require.NoError(t, err)
	user, err := f.store.GetUserByID(t.Context(), id)
	require.NoError(t, err)
	assert.Equal(t, strings.Repeat("é", 32), user.DisplayName)
	assert.Len(t, user.Bio, 500)
}

func TestKeysComeFromTheHomeInstance(t *testing.T) {
	f := newFixture(t)
	id, err := f.service.Resolve(t.Context(), "home.example", "ada")
	require.NoError(t, err)
	device := uuid.New()
	f.home.answers["GET /users/ada/identity"] = reply{status: http.StatusOK, body: `{"master_public_key":"AQI=","self_signing_public_key":"AwQ=","self_signing_signature":"BQY="}`}
	f.home.answers["POST /users/ada/key-packages:claim"] = reply{status: http.StatusOK, body: `[{"device_id":"` + device.String() + `","key_package":"Bw==","last_resort":true}]`}

	identity, remote, err := f.service.RemoteIdentity(t.Context(), id)
	require.NoError(t, err)
	assert.True(t, remote)
	assert.Equal(t, identities.Identity{MasterPublicKey: []byte{1, 2}, SelfSigningPublicKey: []byte{3, 4}, SelfSigningSignature: []byte{5, 6}}, identity)
	packages, remote, err := f.service.RemoteKeyPackages(t.Context(), id)
	require.NoError(t, err)
	assert.True(t, remote)
	require.Len(t, packages, 1)
	assert.Equal(t, device, packages[0].DeviceID)
	assert.True(t, packages[0].LastResort)

	delete(f.home.answers, "GET /users/ada/identity")
	delete(f.home.answers, "POST /users/ada/key-packages:claim")
	_, _, err = f.service.RemoteIdentity(t.Context(), id)
	require.ErrorIs(t, err, identities.ErrNotFound)
	packages, _, err = f.service.RemoteKeyPackages(t.Context(), id)
	require.NoError(t, err)
	assert.Empty(t, packages)
	f.home.down = true
	_, _, err = f.service.RemoteIdentity(t.Context(), id)
	require.ErrorIs(t, err, ErrHomeFailed)
	_, _, err = f.service.RemoteKeyPackages(t.Context(), id)
	require.ErrorIs(t, err, ErrHomeFailed)
}

func TestLocalUsersAreNotRemote(t *testing.T) {
	f := newFixture(t)
	local := uuid.New()
	require.NoError(t, f.store.InsertUser(t.Context(), accountsstore.InsertUserParams{
		ID: local, Username: "grace", DisplayName: "Grace", Email: "grace@example.com", CreatedAt: time.Now(),
	}))
	for _, id := range []uuid.UUID{local, uuid.New()} {
		_, remote, err := f.service.HomeOf(t.Context(), id)
		require.NoError(t, err)
		assert.False(t, remote)
		_, remote, err = f.service.RemoteIdentity(t.Context(), id)
		require.NoError(t, err)
		assert.False(t, remote)
		_, remote, err = f.service.RemoteKeyPackages(t.Context(), id)
		require.NoError(t, err)
		assert.False(t, remote)
	}
	assert.Empty(t, f.home.requests)
	_, err := f.store.UpsertRemoteUser(t.Context(), accountsstore.UpsertRemoteUserParams{
		ID: uuid.New(), Email: "x@remote.invalid", Username: "Bad Name", HomeDomain: "home.example", DisplayName: "x", Now: time.Now(),
	})
	require.Error(t, err, "remote usernames follow the same rules")
	require.NotErrorIs(t, err, ErrNotFound)
}
