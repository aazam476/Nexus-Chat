package push

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aazam476/nexus-chat/apps/server/internal/instanceconfig"
)

func TestRegistrationsAreChecked(t *testing.T) {
	good := webPushRegistration("https://push.example/sub")
	badKey := good
	badKey.P256dh = append([]byte{0x02}, good.P256dh[1:]...)
	tests := map[string]Registration{
		"unknown kind":     {Kind: "carrier-pigeon"},
		"empty handle":     {Kind: kindRelay},
		"not a handle":     {Kind: kindRelay, Handle: "s_secret"},
		"long handle":      {Kind: kindRelay, Handle: "h_" + strings.Repeat("a", 63)},
		"plain HTTP":       withEndpoint(good, "http://push.example/sub"),
		"credentials":      withEndpoint(good, "https://user:pass@push.example/sub"),
		"no host":          withEndpoint(good, "https:///sub"),
		"long endpoint":    withEndpoint(good, "https://push.example/"+strings.Repeat("a", 2048)),
		"compressed point": badKey,
		"short auth":       {Kind: kindWebPush, Endpoint: good.Endpoint, P256dh: good.P256dh, Auth: good.Auth[:8]},
	}
	for name, registration := range tests {
		t.Run(name, func(t *testing.T) {
			require.ErrorIs(t, checkRegistration(registration), ErrInvalidRegistration)
		})
	}
	require.NoError(t, checkRegistration(good))
	require.NoError(t, checkRegistration(Registration{Kind: kindRelay, Handle: "h_abc"}))
}

func withEndpoint(registration Registration, endpoint string) Registration {
	registration.Endpoint = endpoint
	return registration
}

func TestTheModeDecidesWhatMayRegister(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	device := f.device(t, "phone")
	relay := Registration{Kind: kindRelay, Handle: "h_phone"}

	f.settings.domain = ""
	require.ErrorIs(t, f.service.Register(ctx, device, relay), ErrUnavailable, "no domain, no relay")
	f.settings.domain = "home.example"
	f.settings.mode = instanceconfig.PushSelfHosted
	require.ErrorIs(t, f.service.Register(ctx, device, relay), ErrUnavailable)
	require.NoError(t, f.service.Register(ctx, device, webPushRegistration("https://push.example/sub")))
	f.settings.mode = instanceconfig.PushOff
	require.ErrorIs(t, f.service.Register(ctx, device, webPushRegistration("https://push.example/sub")), ErrUnavailable)
	f.settings.err = errors.New("database down")
	require.Error(t, f.service.Register(ctx, device, relay))
	f.settings.mode, f.settings.err = instanceconfig.PushOfficial, nil
	require.NoError(t, f.service.Register(ctx, device, relay))
}

func TestReplacedAndRemovedHandlesAreDeletedAtTheRelay(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	phone := f.relayDevice(t, "phone", "h_first")

	require.NoError(t, f.service.Register(ctx, phone, Registration{Kind: kindRelay, Handle: "h_second"}))
	assert.Equal(t, []string{"h_first"}, f.queuedDeletions(t), "the replaced handle")
	require.NoError(t, f.service.Register(ctx, phone, webPushRegistration("https://push.example/sub")))
	assert.ElementsMatch(t, []string{"h_first", "h_second"}, f.queuedDeletions(t))
	require.NoError(t, f.service.Unregister(ctx, phone.SessionID))
	assert.Zero(t, f.registrations(t))

	laptop := f.relayDevice(t, "laptop", "h_laptop")
	f.exec(t, "DELETE FROM sessions WHERE id = $1", laptop.SessionID)
	assert.Contains(t, f.queuedDeletions(t), "h_laptop", "logging out deletes the session and queues its handle")

	f.relay.deleteErr = errors.New("relay down")
	f.service.sendDeletions(ctx)
	assert.Len(t, f.queuedDeletions(t), 3, "kept for the next try")
	f.relay.deleteErr = nil
	f.service.sendDeletions(ctx)
	assert.ElementsMatch(t, []string{"h_first", "h_second", "h_laptop"}, f.relay.deleted)
	assert.Empty(t, f.queuedDeletions(t))
}

func TestWithoutARelayTheDeletionQueueIsEmptied(t *testing.T) {
	f := newFixture(t)
	phone := f.relayDevice(t, "phone", "h_phone")
	f.service.dependencies.Relay = nil
	require.NoError(t, f.service.queries.DeleteRegistration(context.Background(), phone.SessionID))
	require.Len(t, f.queuedDeletions(t), 1)

	f.service.sendDeletions(context.Background())

	assert.Empty(t, f.queuedDeletions(t))
	f.pool.Close()
	f.service.sendDeletions(context.Background())
}

func TestConfigTellsDevicesHowToRegister(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()

	config, err := f.service.Config(ctx)
	require.NoError(t, err)
	assert.Equal(t, Config{Mode: instanceconfig.PushOfficial, RelayURL: "https://relay.example", PushKey: KeyID(f.pushKey), VAPIDKey: "BVapidKey"}, config)

	f.settings.domain = ""
	config, err = f.service.Config(ctx)
	require.NoError(t, err)
	assert.Empty(t, config.RelayURL, "the relay cannot be used yet")

	f.settings.err = errors.New("database down")
	_, err = f.service.Config(ctx)
	require.Error(t, err)
}
