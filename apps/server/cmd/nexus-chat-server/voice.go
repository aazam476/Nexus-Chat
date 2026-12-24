package main

import (
	"context"
	"net/http"

	"github.com/google/uuid"

	accountsstore "github.com/aazam476/nexus-chat/apps/server/internal/accounts/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/config"
	"github.com/aazam476/nexus-chat/apps/server/internal/conversations"
	"github.com/aazam476/nexus-chat/apps/server/internal/instanceconfig"
	instanceconfigstore "github.com/aazam476/nexus-chat/apps/server/internal/instanceconfig/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/clock"
	"github.com/aazam476/nexus-chat/apps/server/internal/servers"
	"github.com/aazam476/nexus-chat/apps/server/internal/voice"
)

// voiceForwarder gives the gateway and the sweeper, which are built before
// the voice service, a way to reach it.
type voiceForwarder struct {
	service *voice.Service
}

// Relay implements realtime.VoiceRelay.
func (forwarder *voiceForwarder) Relay(ctx context.Context, from uuid.UUID, to uuid.UUID, signal voice.Signal) error {
	if forwarder.service == nil {
		return voice.ErrNotInRoom
	}
	return forwarder.service.Relay(ctx, from, to, signal)
}

// Disconnected implements realtime.Departures.
func (forwarder *voiceForwarder) Disconnected(ctx context.Context, userID uuid.UUID) {
	if forwarder.service != nil {
		forwarder.service.Disconnected(ctx, userID)
	}
}

// newVoice builds voice channels and calls (spec §4.9).
func (app *application) newVoice(configuration config.Config, conversationService *conversations.Service, serverService *servers.Service) *voice.Handler {
	system := clock.System{}
	settings := instanceconfig.NewService(instanceconfigstore.New(app.pool), system, configuration.Domain)
	service := voice.NewService(voice.Dependencies{
		Channels: serverService, Conversations: conversationService, Notifier: app.hub, Settings: settings,
		TURN: voice.NewTURNProbe(configuration.TURNAddress, system), Clock: system,
		Secrets: voice.MediaSecrets{
			LiveKitAPIKey: app.secrets.LiveKitAPIKey, LiveKitAPISecret: app.secrets.LiveKitAPISecret, TURNSecret: app.secrets.TURNSecret,
		},
	})
	app.voice.service = service
	return voice.NewHandler(service, settings, accountsstore.New(app.pool))
}

// liveKitProxy forwards /livekit to LiveKit.
func liveKitProxy(configuration config.Config) http.Handler {
	return voice.LiveKitProxy(configuration.LiveKitURL)
}
