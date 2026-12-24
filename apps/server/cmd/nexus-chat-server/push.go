package main

import (
	"crypto/ed25519"
	"net/http"
	"time"

	"github.com/aazam476/nexus-chat/apps/server/internal/config"
	"github.com/aazam476/nexus-chat/apps/server/internal/instanceconfig"
	instanceconfigstore "github.com/aazam476/nexus-chat/apps/server/internal/instanceconfig/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/clock"
	"github.com/aazam476/nexus-chat/apps/server/internal/push"
)

// relayClientTimeout bounds one call to the push relay.
const relayClientTimeout = 30 * time.Second

// newPush builds push notifications (spec §4.10). The relay is used only
// when PUSH_RELAY_URL names one; Web Push needs nothing configured.
func (app *application) newPush(configuration config.Config, members push.Members) (*push.Service, error) {
	webPush, err := push.NewWebPushSender(app.secrets.VAPIDKey, push.PublicClient())
	if err != nil {
		return nil, err
	}
	pushKey := app.secrets.PushRelayKey.Public().(ed25519.PublicKey) //nolint:forcetypeassert // always this type for an Ed25519 key
	dependencies := push.Dependencies{
		Pool:     app.pool,
		Settings: instanceconfig.NewService(instanceconfigstore.New(app.pool), clock.System{}, configuration.Domain),
		Members:  members, Presence: app.hub, RelayURL: configuration.PushRelayURL, WebPush: webPush,
		PushKey: pushKey, AdminEmail: configuration.AdminEmail, Clock: clock.System{}, Logger: app.logger,
		FederationKey: app.secrets.FederationKey.Public().(ed25519.PublicKey), //nolint:forcetypeassert // always this type for an Ed25519 key
	}
	if configuration.PushRelayURL != "" {
		client := &http.Client{Timeout: relayClientTimeout}
		dependencies.Relay = push.NewRelayClient(configuration.PushRelayURL, app.secrets.PushRelayKey, client)
	}
	return push.NewService(dependencies), nil
}
