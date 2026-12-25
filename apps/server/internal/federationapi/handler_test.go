package federationapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	accountsstore "github.com/aazam476/nexus-chat/apps/server/internal/accounts/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/federation"
	"github.com/aazam476/nexus-chat/apps/server/internal/identities"
	"github.com/aazam476/nexus-chat/apps/server/internal/keypackages"
)

type verifier struct{ err error }

func (v verifier) Verify(*http.Request) (federation.Caller, error) {
	return federation.Caller{Domain: "other.example"}, v.err
}

func (v verifier) VerifyHead(request *http.Request) (federation.Caller, error) {
	return v.Verify(request)
}

type users map[string]accountsstore.User

func (u users) GetUserByUsername(_ context.Context, name string) (accountsstore.User, error) {
	if name == "broken" {
		return accountsstore.User{}, errors.New("database down")
	}
	user, found := u[name]
	if !found {
		return accountsstore.User{}, pgx.ErrNoRows
	}
	return user, nil
}

type identityDirectory map[uuid.UUID]identities.Identity

func (d identityDirectory) Get(_ context.Context, id uuid.UUID) (identities.Identity, error) {
	identity, found := d[id]
	if !found {
		return identities.Identity{}, identities.ErrNotFound
	}
	return identity, nil
}

type packages struct {
	claimers []string
	err      error
	device   uuid.UUID
}

func (p *packages) ClaimAs(_ context.Context, claimer string, _ uuid.UUID) ([]keypackages.Claimed, error) {
	p.claimers = append(p.claimers, claimer)
	return []keypackages.Claimed{{DeviceID: p.device, KeyPackage: []byte{9}}}, p.err
}

type fixture struct {
	handler  *Handler
	verifier *verifier
	packages *packages
	ada      uuid.UUID
}

func newFixture() *fixture {
	ada, grace := uuid.New(), uuid.New()
	remote, now := "third.example", time.Now()
	f := &fixture{verifier: &verifier{}, packages: &packages{device: uuid.New()}, ada: ada}
	f.handler = NewHandler(Dependencies{
		Verifier: f.verifier,
		Users: users{
			"ada":               {ID: ada, Username: "ada", DisplayName: "Ada", Bio: "Engines"},
			"grace":             {ID: grace, Username: "grace", DisplayName: "Grace"},
			"bob@third.example": {ID: uuid.New(), Username: "bob@third.example", HomeDomain: &remote},
			"mallory":           {ID: uuid.New(), Username: "mallory", SuspendedAt: &now},
		},
		Identities:  identityDirectory{ada: {MasterPublicKey: []byte{1}, SelfSigningPublicKey: []byte{2}, SelfSigningSignature: []byte{3}}},
		KeyPackages: f.packages,
		Logger:      slog.New(slog.DiscardHandler),
	}, http.NotFoundHandler())
	return f
}

func (f *fixture) serve(method, path string) (int, map[string]any, []any) {
	recorder := httptest.NewRecorder()
	f.handler.ServeHTTP(recorder, httptest.NewRequestWithContext(context.Background(), method, Prefix+path, nil))
	var object map[string]any
	var list []any
	_ = json.Unmarshal(recorder.Body.Bytes(), &object)
	_ = json.Unmarshal(recorder.Body.Bytes(), &list)
	return recorder.Code, object, list
}

func TestProfilesIdentitiesAndKeyPackages(t *testing.T) {
	f := newFixture()

	status, profile, _ := f.serve(http.MethodGet, "/users/ada")
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, map[string]any{"username": "ada", "display_name": "Ada", "bio": "Engines"}, profile)

	status, identity, _ := f.serve(http.MethodGet, "/users/ada/identity")
	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, "AQ==", identity["master_public_key"])

	status, _, claimed := f.serve(http.MethodPost, "/users/ada/key-packages:claim")
	assert.Equal(t, http.StatusOK, status)
	require.Len(t, claimed, 1)
	assert.Equal(t, f.packages.device.String(), claimed[0].(map[string]any)["device_id"])
	assert.Equal(t, []string{"instance:other.example"}, f.packages.claimers, "claims are limited per instance")
}

func TestOnlyThisInstancesActiveUsersAreServed(t *testing.T) {
	f := newFixture()
	for _, path := range []string{"/users/nobody", "/users/bob@third.example", "/users/mallory", "/users/mallory/identity"} {
		status, body, _ := f.serve(http.MethodGet, path)
		assert.Equal(t, http.StatusNotFound, status, path)
		assert.Equal(t, "user_not_found", body["code"], path)
	}
	status, body, _ := f.serve(http.MethodGet, "/users/grace/identity")
	assert.Equal(t, http.StatusNotFound, status)
	assert.Equal(t, "identity_not_found", body["code"])
	status, _, _ = f.serve(http.MethodGet, "/users/broken")
	assert.Equal(t, http.StatusInternalServerError, status)
}

func TestKeyPackageClaimFailures(t *testing.T) {
	f := newFixture()
	f.packages.err = keypackages.ErrRateLimited
	status, body, _ := f.serve(http.MethodPost, "/users/ada/key-packages:claim")
	assert.Equal(t, http.StatusTooManyRequests, status)
	assert.Equal(t, "rate_limited", body["code"])
	f.packages.err = errors.New("database down")
	status, _, _ = f.serve(http.MethodPost, "/users/ada/key-packages:claim")
	assert.Equal(t, http.StatusInternalServerError, status)
	status, _, _ = f.serve(http.MethodPost, "/users/nobody/key-packages:claim")
	assert.Equal(t, http.StatusNotFound, status)
}

func TestUnverifiedRequestsAreRefused(t *testing.T) {
	cases := map[error]struct {
		status int
		code   string
	}{
		federation.ErrDenied:          {http.StatusForbidden, "federation_denied"},
		federation.ErrBadActor:        {http.StatusForbidden, "federation_bad_actor"},
		federation.ErrUnauthenticated: {http.StatusUnauthorized, "federation_unauthenticated"},
		federation.ErrReplayed:        {http.StatusUnauthorized, "federation_unauthenticated"},
		errors.New("database down"):   {http.StatusInternalServerError, "internal_error"},
	}
	for refusal, want := range cases {
		f := newFixture()
		f.verifier.err = refusal
		status, body, _ := f.serve(http.MethodGet, "/users/ada")
		assert.Equal(t, want.status, status, refusal.Error())
		assert.Equal(t, want.code, body["code"], refusal.Error())
	}
}
