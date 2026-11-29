package push

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aazam476/nexus-chat/apps/server/internal/instanceconfig"
)

func TestTheRelayStatusFollowsRegistration(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	status := func() RelayStatus {
		t.Helper()
		got, err := f.service.Relay(ctx)
		require.NoError(t, err)
		return got
	}

	assert.Equal(t, RelayPending, status().State)
	f.service.EnsureRegistered(ctx)
	assert.Equal(t, RelayStatus{State: RelayRegistered, URL: "https://relay.example", CheckedAt: &now}, status())

	f.relay.registerErr = &RefusedError{Status: 403, Code: "instance_blocked", Reason: "spam"}
	f.service.EnsureRegistered(ctx)
	assert.Equal(t, RelayBlocked, status().State)
	assert.Equal(t, "spam", status().Reason)

	f.relay.registerErr = &RefusedError{Status: 400, Code: "key_not_published", Message: "no key"}
	f.service.EnsureRegistered(ctx)
	assert.Equal(t, RelayFailing, status().State)
	assert.Contains(t, status().Reason, "key_not_published")

	f.settings.domain = ""
	assert.Equal(t, RelayNotConfigured, status().State)
	f.settings.mode = instanceconfig.PushSelfHosted
	assert.Equal(t, RelayNotUsed, status().State)

	f.settings.err = errors.New("database down")
	_, err := f.service.Relay(ctx)
	require.Error(t, err)
	f.service.EnsureRegistered(ctx)
	assert.Len(t, f.relay.registered, 3, "nothing is registered without the settings")
}

func TestWithoutARelayURLTheRelayIsNotConfigured(t *testing.T) {
	f := newFixture(t)
	f.service.dependencies.Relay = nil

	status, err := f.service.Relay(context.Background())

	require.NoError(t, err)
	assert.Equal(t, RelayNotConfigured, status.State)
}

func TestChangingTheModeTidiesUp(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	f.relayDevice(t, "phone", "h_phone")
	f.webPushDevice(t, "browser", "https://push.example/sub")

	require.NoError(t, f.service.SetMode(ctx, instanceconfig.PushSelfHosted))
	assert.Equal(t, 1, f.registrations(t), "relay registrations are dropped, Web Push kept")
	assert.Equal(t, []string{"h_phone"}, f.queuedDeletions(t))

	require.NoError(t, f.service.SetMode(ctx, instanceconfig.PushOfficial))
	assert.Equal(t, []string{"home.example"}, f.relay.registered, "choosing the relay registers right away")
	require.ErrorIs(t, f.service.SetMode(ctx, "loud"), instanceconfig.ErrInvalidPushMode)
}
