package push

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	accountsstore "github.com/aazam476/nexus-chat/apps/server/internal/accounts/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/api"
	"github.com/aazam476/nexus-chat/apps/server/internal/auth/session"
)

func (f *fixture) handler() *Handler {
	return NewHandler(f.service, accountsstore.New(f.pool))
}

func signedIn(device Device) context.Context {
	return session.WithPrincipal(context.Background(), session.Principal{UserID: device.UserID, SessionID: device.SessionID, AuthenticatedAt: now})
}

func (f *fixture) admin(t *testing.T) Device {
	t.Helper()
	userID := uuid.New()
	require.NoError(t, accountsstore.New(f.pool).InsertUser(context.Background(), accountsstore.InsertUserParams{
		ID: userID, Username: "boss", DisplayName: "Boss", Email: "boss@example.com", IsInstanceAdmin: true, CreatedAt: now,
	}))
	return f.session(t, userID)
}

func text(value string) *string { return &value }

func TestDiscoveryAndConfig(t *testing.T) {
	f := newFixture(t)
	handler := f.handler()
	ctx := signedIn(f.device(t, "phone"))

	discovery, err := handler.GetInstanceDiscovery(ctx, api.GetInstanceDiscoveryRequestObject{})
	require.NoError(t, err)
	assert.Equal(t, api.GetInstanceDiscovery200JSONResponse{Domain: text("home.example"), PushKey: KeyID(f.pushKey), VapidKey: "BVapidKey"}, discovery)
	f.settings.domain = ""
	discovery, err = handler.GetInstanceDiscovery(ctx, api.GetInstanceDiscoveryRequestObject{})
	require.NoError(t, err)
	assert.Nil(t, discovery.(api.GetInstanceDiscovery200JSONResponse).Domain)

	config, err := handler.GetPushConfig(ctx, api.GetPushConfigRequestObject{})
	require.NoError(t, err)
	assert.Nil(t, config.(api.GetPushConfig200JSONResponse).RelayUrl, "no domain yet")
	f.settings.domain = "home.example"
	config, err = handler.GetPushConfig(ctx, api.GetPushConfigRequestObject{})
	require.NoError(t, err)
	assert.Equal(t, api.GetPushConfig200JSONResponse{Mode: api.PushModeOfficial, RelayUrl: text("https://relay.example"), InstancePushKey: KeyID(f.pushKey), VapidPublicKey: "BVapidKey"}, config)
}

func TestRegisteringOverHTTP(t *testing.T) {
	f := newFixture(t)
	handler := f.handler()
	ctx := signedIn(f.device(t, "phone"))
	put := func(body api.PushRegistration) api.SetPushRegistrationResponseObject {
		t.Helper()
		response, err := handler.SetPushRegistration(ctx, api.SetPushRegistrationRequestObject{Body: &body})
		require.NoError(t, err)
		return response
	}
	subscription := webPushRegistration("https://push.example/sub")
	encode := base64.RawURLEncoding.EncodeToString

	assert.IsType(t, api.SetPushRegistration204Response{}, put(api.PushRegistration{Kind: api.PushRegistrationKindRelay, Handle: text("h_phone")}))
	assert.IsType(t, api.SetPushRegistration204Response{}, put(api.PushRegistration{
		Kind: api.PushRegistrationKindWebpush, Endpoint: text(subscription.Endpoint), P256dh: text(encode(subscription.P256dh)), Auth: text(encode(subscription.Auth)),
	}))
	assert.IsType(t, api.SetPushRegistration422JSONResponse{}, put(api.PushRegistration{Kind: api.PushRegistrationKindWebpush, P256dh: text("!!")}))
	assert.IsType(t, api.SetPushRegistration422JSONResponse{}, put(api.PushRegistration{Kind: api.PushRegistrationKindWebpush, Auth: text("!!")}))
	assert.IsType(t, api.SetPushRegistration422JSONResponse{}, put(api.PushRegistration{Kind: api.PushRegistrationKindRelay}))
	f.settings.domain = ""
	assert.IsType(t, api.SetPushRegistration409JSONResponse{}, put(api.PushRegistration{Kind: api.PushRegistrationKindRelay, Handle: text("h_phone")}))

	deleted, err := handler.DeletePushRegistration(ctx, api.DeletePushRegistrationRequestObject{})
	require.NoError(t, err)
	assert.IsType(t, api.DeletePushRegistration204Response{}, deleted)
	assert.Zero(t, f.registrations(t))
}

func TestSettingsOverHTTP(t *testing.T) {
	f := newFixture(t)
	handler := f.handler()
	ctx := signedIn(f.device(t, "phone"))
	scopeID := uuid.New()
	until := now.Add(time.Hour)

	_, err := handler.SetNotificationPreferences(ctx, api.SetNotificationPreferencesRequestObject{Body: &api.NotificationPreferences{Dnd: true, ShowPreview: false}})
	require.NoError(t, err)
	preferences, err := handler.GetNotificationPreferences(ctx, api.GetNotificationPreferencesRequestObject{})
	require.NoError(t, err)
	assert.Equal(t, api.GetNotificationPreferences200JSONResponse{Dnd: true}, preferences)

	set, err := handler.SetNotificationScope(ctx, api.SetNotificationScopeRequestObject{
		Kind: api.NotificationScopeKindServer, ScopeId: scopeID, Body: &api.NotificationScopeSetting{Level: api.NotificationLevelMentions, MutedUntil: &until},
	})
	require.NoError(t, err)
	assert.IsType(t, api.SetNotificationScope204Response{}, set)
	invalid, err := handler.SetNotificationScope(ctx, api.SetNotificationScopeRequestObject{
		Kind: "planet", ScopeId: scopeID, Body: &api.NotificationScopeSetting{Level: api.NotificationLevelAll},
	})
	require.NoError(t, err)
	assert.IsType(t, api.SetNotificationScope400JSONResponse{}, invalid)
	scopes, err := handler.ListNotificationScopes(ctx, api.ListNotificationScopesRequestObject{})
	require.NoError(t, err)
	listed := scopes.(api.ListNotificationScopes200JSONResponse).Scopes
	require.Len(t, listed, 1)
	assert.Equal(t, api.NotificationLevelMentions, listed[0].Level)

	for _, kind := range []api.NotificationScopeKind{api.NotificationScopeKindServer, "planet"} {
		reset, err := handler.ResetNotificationScope(ctx, api.ResetNotificationScopeRequestObject{Kind: kind, ScopeId: scopeID})
		require.NoError(t, err)
		assert.IsType(t, api.ResetNotificationScope204Response{}, reset)
	}
}

func TestOnlyAdminsChangeThePushMode(t *testing.T) {
	f := newFixture(t)
	handler := f.handler()
	member := signedIn(f.device(t, "member"))
	admin := signedIn(f.admin(t))

	got, err := handler.GetPushSettings(member, api.GetPushSettingsRequestObject{})
	require.NoError(t, err)
	assert.IsType(t, api.GetPushSettings403JSONResponse{}, got)
	changed, err := handler.UpdatePushSettings(member, api.UpdatePushSettingsRequestObject{Body: &api.PushSettingsUpdate{Mode: api.PushModeOff}})
	require.NoError(t, err)
	assert.IsType(t, api.UpdatePushSettings403JSONResponse{}, changed)

	changed, err = handler.UpdatePushSettings(admin, api.UpdatePushSettingsRequestObject{Body: &api.PushSettingsUpdate{Mode: api.PushModeOfficial}})
	require.NoError(t, err)
	assert.IsType(t, api.UpdatePushSettings204Response{}, changed)
	got, err = handler.GetPushSettings(admin, api.GetPushSettingsRequestObject{})
	require.NoError(t, err)
	assert.Equal(t, api.GetPushSettings200JSONResponse{Mode: api.PushModeOfficial, Relay: api.PushRelayStatus{
		State: api.PushRelayStatusStateRegistered, Url: text("https://relay.example"), CheckedAt: &now,
	}}, got)

	f.relay.registerErr = &RefusedError{Code: "instance_blocked", Reason: "spam"}
	f.service.EnsureRegistered(context.Background())
	got, err = handler.GetPushSettings(admin, api.GetPushSettingsRequestObject{})
	require.NoError(t, err)
	assert.Equal(t, text("spam"), got.(api.GetPushSettings200JSONResponse).Relay.Reason)

	invalid, err := handler.UpdatePushSettings(admin, api.UpdatePushSettingsRequestObject{Body: &api.PushSettingsUpdate{Mode: "loud"}})
	require.NoError(t, err)
	assert.IsType(t, api.UpdatePushSettings400JSONResponse{}, invalid)
}

func TestHandlersNeedASession(t *testing.T) {
	f := newFixture(t)
	handler := f.handler()
	ctx := context.Background()

	_, err := handler.SetPushRegistration(ctx, api.SetPushRegistrationRequestObject{Body: &api.PushRegistration{}})
	require.ErrorIs(t, err, errNoPrincipal)
	_, err = handler.DeletePushRegistration(ctx, api.DeletePushRegistrationRequestObject{})
	require.ErrorIs(t, err, errNoPrincipal)
	_, err = handler.GetNotificationPreferences(ctx, api.GetNotificationPreferencesRequestObject{})
	require.ErrorIs(t, err, errNoPrincipal)
	_, err = handler.SetNotificationPreferences(ctx, api.SetNotificationPreferencesRequestObject{Body: &api.NotificationPreferences{}})
	require.ErrorIs(t, err, errNoPrincipal)
	_, err = handler.ListNotificationScopes(ctx, api.ListNotificationScopesRequestObject{})
	require.ErrorIs(t, err, errNoPrincipal)
	_, err = handler.SetNotificationScope(ctx, api.SetNotificationScopeRequestObject{Body: &api.NotificationScopeSetting{}})
	require.ErrorIs(t, err, errNoPrincipal)
	_, err = handler.ResetNotificationScope(ctx, api.ResetNotificationScopeRequestObject{})
	require.ErrorIs(t, err, errNoPrincipal)
	_, err = handler.GetPushSettings(ctx, api.GetPushSettingsRequestObject{})
	require.Error(t, err)
	_, err = handler.UpdatePushSettings(ctx, api.UpdatePushSettingsRequestObject{Body: &api.PushSettingsUpdate{}})
	require.Error(t, err)
}

func TestHandlersReportFailures(t *testing.T) {
	f := newFixture(t)
	handler := f.handler()
	ctx := signedIn(f.admin(t))
	f.settings.err = context.DeadlineExceeded
	_, err := handler.GetInstanceDiscovery(ctx, api.GetInstanceDiscoveryRequestObject{})
	require.Error(t, err)
	_, err = handler.GetPushConfig(ctx, api.GetPushConfigRequestObject{})
	require.Error(t, err)
	_, err = handler.SetPushRegistration(ctx, api.SetPushRegistrationRequestObject{Body: &api.PushRegistration{Kind: api.PushRegistrationKindRelay, Handle: text("h_x")}})
	require.Error(t, err)
	_, err = handler.GetPushSettings(ctx, api.GetPushSettingsRequestObject{})
	require.Error(t, err)
	f.settings.err = nil
	f.pool.Close()
	for _, call := range []func() error{
		func() error {
			_, err := handler.DeletePushRegistration(ctx, api.DeletePushRegistrationRequestObject{})
			return err
		},
		func() error {
			_, err := handler.GetNotificationPreferences(ctx, api.GetNotificationPreferencesRequestObject{})
			return err
		},
		func() error {
			_, err := handler.SetNotificationPreferences(ctx, api.SetNotificationPreferencesRequestObject{Body: &api.NotificationPreferences{}})
			return err
		},
		func() error {
			_, err := handler.ListNotificationScopes(ctx, api.ListNotificationScopesRequestObject{})
			return err
		},
		func() error {
			_, err := handler.SetNotificationScope(ctx, api.SetNotificationScopeRequestObject{Kind: api.NotificationScopeKindServer, Body: &api.NotificationScopeSetting{Level: api.NotificationLevelAll}})
			return err
		},
		func() error {
			_, err := handler.ResetNotificationScope(ctx, api.ResetNotificationScopeRequestObject{Kind: api.NotificationScopeKindServer})
			return err
		},
		func() error {
			_, err := handler.UpdatePushSettings(ctx, api.UpdatePushSettingsRequestObject{Body: &api.PushSettingsUpdate{Mode: api.PushModeOff}})
			return err
		},
	} {
		require.Error(t, call())
	}
}

func TestDiscoveryPublishesTheFederationKey(t *testing.T) {
	f := newFixture(t)
	public, _, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)
	f.service.dependencies.FederationKey = public
	handler := f.handler()

	response, err := handler.GetInstanceDiscovery(t.Context(), api.GetInstanceDiscoveryRequestObject{})

	require.NoError(t, err)
	discovery := response.(api.GetInstanceDiscovery200JSONResponse) //nolint:forcetypeassert // the test fails on a panic too
	assert.Equal(t, api.InstanceDiscoveryProtocolNexusChatFederation, *discovery.Protocol)
	assert.Equal(t, []string{"1"}, *discovery.Versions)
	assert.Equal(t, "https://home.example/federation/v1", *discovery.ApiBase)
	assert.Equal(t, "https://home.example", *discovery.ClientBase)
	assert.Equal(t, []api.FederationKey{{Keyid: KeyID(public), Alg: api.FederationKeyAlgEd25519, PublicKey: KeyID(public)}}, *discovery.Keys)
	assert.Equal(t, "wss://home.example/livekit", discovery.Voice.LivekitUrl)
}
