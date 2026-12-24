package main

import (
	"context"
	"errors"
	"net/http"
	"path/filepath"
	"time"

	"github.com/aazam476/nexus-chat/apps/server/internal/accountdeletion"

	"github.com/google/uuid"

	accountsstore "github.com/aazam476/nexus-chat/apps/server/internal/accounts/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/admin"
	"github.com/aazam476/nexus-chat/apps/server/internal/attachments"
	attachmentsstore "github.com/aazam476/nexus-chat/apps/server/internal/attachments/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/config"
	"github.com/aazam476/nexus-chat/apps/server/internal/conversations"
	conversationsstore "github.com/aazam476/nexus-chat/apps/server/internal/conversations/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/delivery"
	deliverystore "github.com/aazam476/nexus-chat/apps/server/internal/delivery/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/federationapi"
	eventsstore "github.com/aazam476/nexus-chat/apps/server/internal/federationevents/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/httpserver"
	"github.com/aazam476/nexus-chat/apps/server/internal/identities"
	identitiesstore "github.com/aazam476/nexus-chat/apps/server/internal/identities/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/instanceconfig"
	instanceconfigstore "github.com/aazam476/nexus-chat/apps/server/internal/instanceconfig/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/keybackup"
	keybackupstore "github.com/aazam476/nexus-chat/apps/server/internal/keybackup/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/keypackages"
	keypackagesstore "github.com/aazam476/nexus-chat/apps/server/internal/keypackages/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/linkpreview"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/clock"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/filestore"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/ratelimit"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/secretbox"
	"github.com/aazam476/nexus-chat/apps/server/internal/push"
	"github.com/aazam476/nexus-chat/apps/server/internal/servers"
	serversstore "github.com/aazam476/nexus-chat/apps/server/internal/servers/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/social"
	socialstore "github.com/aazam476/nexus-chat/apps/server/internal/social/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/webclient"
)

// webClient serves the web build from directory, or nothing when the
// server runs without one (development, API-only deployments).
func webClient(directory string) http.Handler {
	if directory == "" {
		return nil
	}
	return webclient.NewHandler(directory)
}

// newKeyPackagesHandler builds the MLS key-package directory. Claims are
// limited per claiming user (60 a minute, bursts of 20), so nobody can
// drain another user's packages.
func (app *application) newKeyPackages() *keypackages.Service {
	system := clock.System{}
	return keypackages.NewService(
		keypackagesstore.NewStock(app.pool), ratelimit.New(ratelimit.PerMinute(60, 20), system), system,
	).WithRemote(app.remote)
}

// newIdentities builds the published-identity directory.
func (app *application) newIdentities() *identities.Service {
	return identities.NewService(identitiesstore.New(app.pool), clock.System{}).WithRemote(app.remote)
}

// newKeyBackupHandler builds the encrypted key-backup store.
func (app *application) newKeyBackupHandler() *keybackup.Handler {
	return keybackup.NewHandler(keybackup.NewService(keybackupstore.New(app.pool), clock.System{}))
}

// addEncryptionFeatures adds what end-to-end encryption needs from the
// server: the key-package directory, published identities and the key backup.
func (app *application) addEncryptionFeatures(features *httpserver.Features) {
	features.KeyPackages = keypackages.NewHandler(app.keyPackages)
	features.Identities = identities.NewHandler(app.identities)
	features.Instances = federationapi.NewInstancesHandler(eventsstore.New(app.pool))
	features.KeyBackup = app.newKeyBackupHandler()
}

// allFeatures builds every feature. The later ones need the realtime hub,
// which buildRealtimeAndProfiles creates.
func (app *application) allFeatures(ctx context.Context, configuration config.Config) (httpserver.Features, error) {
	// The Admin panel installs certificates, so the manager exists before
	// the features are built.
	roots, err := federationRoots(configuration.FederationCAFile)
	if err != nil {
		return httpserver.Features{}, err
	}
	app.certificates = app.newCertificateManager(configuration, roots)
	if app.federationParts, err = app.newFederation(configuration); err != nil {
		return httpserver.Features{}, err
	}
	app.keyPackages, app.identities = app.newKeyPackages(), app.newIdentities()
	features, err := app.buildFeatures(ctx, configuration)
	if err != nil {
		return httpserver.Features{}, err
	}
	features.Profiles = app.buildRealtimeAndProfiles(configuration)
	app.hub.ForwardTo(app.outbox) // other instances' users get events through their own
	app.addEncryptionFeatures(&features)
	if err := app.addSocialFeatures(&features, configuration); err != nil {
		return httpserver.Features{}, err
	}
	return features, nil
}

// addSocialFeatures adds servers, friends, blocks and privacy, DMs and
// group DMs, and the MLS delivery service. Friend requests are limited per sender (30
// a minute, bursts of 10). Changes reach users' devices through the
// realtime hub, so it must exist already.
func (app *application) addSocialFeatures(features *httpserver.Features, configuration config.Config) error {
	system := clock.System{}
	// Conversations and servers tell the delivery service when someone
	// leaves a group, and the delivery service asks conversations who is in
	// them; the forwarder lets each be built with the other.
	leaves := &leaveForwarder{}
	serverService := app.newServers(configuration, leaves, system)
	app.serverService = serverService
	features.Servers = servers.NewHandler(serverService)
	app.deletions = app.newDeletions(configuration, serverService)
	features.Deletion = accountdeletion.NewHandler(app.deletions)
	socialService := app.newSocial(serverService, system)
	features.Social = social.NewHandler(socialService)
	conversationService := conversations.NewService(conversations.Dependencies{
		Store: conversationsstore.NewWriter(app.pool), Policy: socialService, Notifier: app.hub, Members: leaves, Clock: system,
		MaximumGroupMembers: configuration.GroupDMMaxMembers,
		// Icon changes are limited per user, like profile pictures.
		Icons: conversations.Icons{
			Files:   filestore.NewLocal(filepath.Join(configuration.DataDirectory, "files")),
			Limiter: ratelimit.New(ratelimit.PerMinute(10, 5), system), Logger: app.logger,
		},
	})
	deliveryService, err := app.newDelivery(features, configuration, conversationService, serverService)
	if err != nil {
		return err
	}
	leaves.delivery = deliveryService
	app.typing.conversations = conversationService
	app.typing.servers = serverService
	features.Conversations = conversations.NewHandler(conversationService)
	features.Voice = app.newVoice(configuration, conversationService, serverService)
	features.LinkPreviews = linkpreview.NewHandler(linkpreview.NewService(linkpreview.Options{
		Switch: instanceconfig.NewService(instanceconfigstore.New(app.pool), system, configuration.Domain),
		// Previews are limited per user: 30 a minute, bursts of 10.
		Limiter: ratelimit.New(ratelimit.PerMinute(30, 10), system),
	}))
	features.Attachments = attachments.NewHandler(attachments.NewService(attachments.Dependencies{
		Store: attachmentsstore.New(app.pool), Files: filestore.NewLocal(filepath.Join(configuration.DataDirectory, "files")),
		Members: conversationService, Limits: instanceconfig.NewService(instanceconfigstore.New(app.pool), system, configuration.Domain),
		// Uploads are limited per user: 60 a minute, bursts of 20.
		Limiter: ratelimit.New(ratelimit.PerMinute(60, 20), system), Clock: system,
	}))
	features.Delivery = delivery.NewHandler(deliveryService)
	features.Reports = app.newReports(deliveryService, serverService, configuration)
	features.InstanceAdmin = app.newInstanceAdmin(serverService, configuration)
	return nil
}

// newSocial makes the social graph, which reaches other instances' users
// through their own instances.
func (app *application) newSocial(serverService *servers.Service, system clock.Clock) *social.Service {
	app.social = social.NewService(social.Dependencies{
		Store: socialstore.New(app.pool), Notifier: app.hub, Servers: serverService,
		Limiter: ratelimit.New(ratelimit.PerMinute(30, 10), system), Clock: system, Peers: app.remote.Peers(),
	})
	return app.social
}

// newDelivery makes the delivery service and the push notifications it
// triggers.
func (app *application) newDelivery(
	features *httpserver.Features, configuration config.Config, conversationService *conversations.Service, serverService *servers.Service,
) (*delivery.Service, error) {
	pushService, err := app.newPush(configuration, conversationService)
	if err != nil {
		return nil, err
	}
	app.push = pushService
	features.Push = push.NewHandler(pushService, accountsstore.New(app.pool))
	return delivery.NewService(delivery.Dependencies{
		Store: deliverystore.NewWriter(app.pool), Members: conversationService, Channels: serverService, Notifier: app.hub,
		Pusher: pushService, DirectiveKey: app.secrets.FederationKey, Clock: clock.System{},
	}), nil
}

// newServers makes the servers service. Icon changes are limited per
// user, like profile pictures and group icons.
func (app *application) newServers(configuration config.Config, leaves servers.AudienceListener, system clock.Clock) *servers.Service {
	return servers.NewService(servers.Dependencies{
		Store: serversstore.NewWriter(app.pool), Notifier: app.hub, Audiences: leaves, Clock: system,
		Icons: servers.Icons{
			Files:   filestore.NewLocal(filepath.Join(configuration.DataDirectory, "files")),
			Limiter: ratelimit.New(ratelimit.PerMinute(10, 5), system), Logger: app.logger,
		},
	})
}

// leaveForwarder passes conversations' and servers' leave events to the
// delivery service.
type leaveForwarder struct {
	delivery *delivery.Service
}

// MemberLeft implements conversations.MembershipListener and
// servers.AudienceListener.
func (forwarder *leaveForwarder) MemberLeft(ctx context.Context, conversationID uuid.UUID, userID uuid.UUID) error {
	return forwarder.delivery.MemberLeft(ctx, conversationID, userID)
}

// PurgeMessages implements servers.AudienceListener.
func (forwarder *leaveForwarder) PurgeMessages(ctx context.Context, audienceIDs []uuid.UUID, userID uuid.UUID, since time.Time) (int64, error) {
	return forwarder.delivery.PurgeMessages(ctx, audienceIDs, userID, since)
}

// typingForwarder answers the gateway's typing questions from the
// conversations and servers features. Someone who may not send in a conversation is
// told nothing went wrong, and nobody hears them.
type typingForwarder struct {
	conversations *conversations.Service
	servers       *servers.Service
}

// TypingRecipients implements realtime.TypingRelay.
func (forwarder *typingForwarder) TypingRecipients(ctx context.Context, conversationID uuid.UUID, userID uuid.UUID) ([]uuid.UUID, error) {
	recipients, err := forwarder.conversations.TypingRecipients(ctx, conversationID, userID)
	if errors.Is(err, conversations.ErrNotFound) {
		return nil, nil
	}
	return recipients, err
}

// ChannelTypingRecipients implements realtime.TypingRelay for server channels.
func (forwarder *typingForwarder) ChannelTypingRecipients(ctx context.Context, channelID uuid.UUID, userID uuid.UUID) ([]uuid.UUID, error) {
	recipients, err := forwarder.servers.ChannelTypingRecipients(ctx, channelID, userID)
	if errors.Is(err, servers.ErrNotFound) || errors.Is(err, servers.ErrNoChannel) || errors.Is(err, servers.ErrCannotType) {
		return nil, nil
	}
	return recipients, err
}

// newMailSettings manages SMTP settings; the limit on test emails stops a
// script from flooding the mail server.
func newMailSettings(settings *instanceconfig.Service, box *secretbox.Box) *admin.MailSettings {
	return admin.NewMailSettings(admin.MailDependencies{
		Settings: settings, Box: box, NewSender: newMailer,
		TestLimiter: ratelimit.New(ratelimit.PerMinute(3, 3), clock.System{}),
	})
}
