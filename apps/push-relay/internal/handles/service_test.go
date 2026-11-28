package handles

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aazam476/nexus-chat/apps/push-relay/internal/clock"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/instances"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/relaydbtest"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/tokenbox"
)

var start = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

// movingClock is a clock a test moves forward by hand.
type movingClock struct{ now time.Time }

func (moving *movingClock) Now() time.Time { return moving.now }

type fixture struct {
	service  *Service
	pool     *pgxpool.Pool
	registry *instances.Registry
	clock    *movingClock
	home     instances.Instance
	other    instances.Instance
}

type keys map[string][]byte

func (published keys) PushKey(_ context.Context, domain string) ([]byte, error) {
	return published[domain], nil
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	pool := relaydbtest.NewMigratedPool(t)
	moving := &movingClock{now: start}
	published := keys{}
	registry := instances.NewRegistry(pool, published, clock.Fixed{Time: start})
	box, err := tokenbox.New(bytes.Repeat([]byte{7}, 32))
	require.NoError(t, err)
	service := NewService(Dependencies{
		Pool: pool, Instances: registry, Box: box, Clock: moving,
		Apps: Apps{PlatformAPNs: {"chat.nexus.app"}, PlatformFCM: {"chat.nexus.app", "chat.nexus.app.beta"}},
	})
	return fixture{
		service: service, pool: pool, registry: registry, clock: moving,
		home: register(t, registry, published, "home.example"), other: register(t, registry, published, "other.example"),
	}
}

func register(t *testing.T, registry *instances.Registry, published keys, domain string) instances.Instance {
	t.Helper()
	public, private, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)
	published[domain] = public
	instance, err := registry.Register(context.Background(), instances.Registration{
		Domain: domain, PublicKey: public, Timestamp: start.Unix(),
		Proof: ed25519.Sign(private, instances.RegistrationMessage(domain, public, start.Unix())),
	})
	require.NoError(t, err)
	return instance
}

func (fixture fixture) create(t *testing.T, instance instances.Instance, token string) Created {
	t.Helper()
	created, err := fixture.service.Create(context.Background(), Registration{
		Platform: PlatformFCM, Token: token, InstanceKey: instance.PublicKey, AppID: "chat.nexus.app",
	})
	require.NoError(t, err)
	return created
}

func TestCreateIssuesAHandleBoundToTheInstance(t *testing.T) {
	fixture := newFixture(t)
	created := fixture.create(t, fixture.home, "fcm-token-1")

	assert.True(t, strings.HasPrefix(created.Handle, "h_"))
	assert.True(t, strings.HasPrefix(created.Secret, "s_"))
	target, err := fixture.service.Resolve(context.Background(), fixture.home.ID, created.Handle)
	require.NoError(t, err)
	assert.Equal(t, Target{
		Key: target.Key, Platform: PlatformFCM, AppID: "chat.nexus.app", Token: "fcm-token-1",
		tokenHash: tokenHash(PlatformFCM, "fcm-token-1"),
	}, target)

	_, err = fixture.service.Resolve(context.Background(), fixture.other.ID, created.Handle)
	require.ErrorIs(t, err, ErrWrongInstance)

	var stored []byte
	require.NoError(t, fixture.pool.QueryRow(context.Background(), "SELECT sealed_token FROM handles").Scan(&stored))
	assert.NotContains(t, string(stored), "fcm-token-1", "the token is stored encrypted")
}

func TestCreateRefusesWhatTheRelayCannotServe(t *testing.T) {
	fixture := newFixture(t)
	ctx := context.Background()
	registration := Registration{Platform: PlatformFCM, Token: "t", InstanceKey: fixture.home.PublicKey, AppID: "chat.nexus.app"}
	tests := map[string]struct {
		change func(*Registration)
		err    error
	}{
		"unknown app":      {func(r *Registration) { r.AppID = "com.example.clone" }, ErrAppUnknown},
		"app on platform":  {func(r *Registration) { r.Platform = PlatformAPNs; r.AppID = "chat.nexus.app.beta" }, ErrAppUnknown},
		"unknown platform": {func(r *Registration) { r.Platform = "wns" }, ErrAppUnknown},
		"empty token":      {func(r *Registration) { r.Token = "" }, ErrTokenInvalid},
		"huge token":       {func(r *Registration) { r.Token = strings.Repeat("x", 4097) }, ErrTokenInvalid},
		"unknown instance": {func(r *Registration) { r.InstanceKey = make([]byte, 32) }, instances.ErrInstanceUnknown},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			changed := registration
			test.change(&changed)
			_, err := fixture.service.Create(ctx, changed)
			assert.ErrorIs(t, err, test.err)
		})
	}

	require.NoError(t, fixture.registry.AddBlock(ctx, instances.BlockDomain, "home.example", "spam"))
	_, err := fixture.service.Create(ctx, registration)
	assert.Equal(t, instances.BlockedError{Reason: "spam"}, err)
}

func TestRegisteringTheSameTokenAgainReplacesTheOldHandle(t *testing.T) {
	fixture := newFixture(t)
	first := fixture.create(t, fixture.home, "same-token")
	elsewhere := fixture.create(t, fixture.other, "same-token")
	second := fixture.create(t, fixture.home, "same-token")

	_, err := fixture.service.Resolve(context.Background(), fixture.home.ID, first.Handle)
	require.ErrorIs(t, err, ErrHandleUnknown)
	_, err = fixture.service.Resolve(context.Background(), fixture.home.ID, second.Handle)
	require.NoError(t, err)
	_, err = fixture.service.Resolve(context.Background(), fixture.other.ID, elsewhere.Handle)
	assert.NoError(t, err, "another instance's handle for the same device is kept")
}

func TestResolveRefusesForgedAndMalformedHandles(t *testing.T) {
	fixture := newFixture(t)
	created := fixture.create(t, fixture.home, "token")
	forged := created.Handle[:len(created.Handle)-1] + "A"
	if forged == created.Handle {
		forged = created.Handle[:len(created.Handle)-1] + "B"
	}
	for _, handle := range []string{forged, "", "h_", "h_!!", "x_" + created.Handle[2:], created.Secret, "h_AAAA"} {
		_, err := fixture.service.Resolve(context.Background(), fixture.home.ID, handle)
		assert.ErrorIs(t, err, ErrHandleUnknown, handle)
	}
}
