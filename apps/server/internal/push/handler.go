package push

import (
	"context"
	"encoding/base64"
	"errors"

	"github.com/aazam476/nexus-chat/apps/server/internal/accounts"
	"github.com/aazam476/nexus-chat/apps/server/internal/api"
	"github.com/aazam476/nexus-chat/apps/server/internal/auth/session"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/apiresponse"
)

// errNoPrincipal means a handler that needs a session ran without one: a
// wiring bug, since the session middleware runs first.
var errNoPrincipal = errors.New("no session in the request context")

// Handler serves the notifications API and the instance's discovery
// document.
type Handler struct {
	service *Service
	users   accounts.UserReader
}

// NewHandler returns a Handler; users is used to check instance admins.
func NewHandler(service *Service, users accounts.UserReader) *Handler {
	return &Handler{service: service, users: users}
}

func device(ctx context.Context) (Device, error) {
	principal, ok := session.PrincipalFrom(ctx)
	if !ok {
		return Device{}, errNoPrincipal
	}
	return Device{UserID: principal.UserID, SessionID: principal.SessionID}, nil
}

// GetInstanceDiscovery answers GET /.well-known/nexus-chat.
func (handler *Handler) GetInstanceDiscovery(ctx context.Context, _ api.GetInstanceDiscoveryRequestObject) (api.GetInstanceDiscoveryResponseObject, error) {
	domain, err := handler.service.dependencies.Settings.Domain(ctx)
	if err != nil {
		return nil, err
	}
	discovery := api.GetInstanceDiscovery200JSONResponse{
		PushKey: KeyID(handler.service.dependencies.PushKey), VapidKey: handler.service.dependencies.WebPush.PublicKey(),
	}
	if domain != "" {
		discovery.Domain = &domain
		handler.addFederation((*api.InstanceDiscovery)(&discovery), domain)
	}
	return discovery, nil
}

// addFederation fills in the federation fields of an instance with a domain
// (docs/federation-protocol.md §3).
func (handler *Handler) addFederation(discovery *api.InstanceDiscovery, domain string) {
	key := handler.service.dependencies.FederationKey
	if len(key) == 0 {
		return
	}
	base := "https://" + domain
	protocol := api.InstanceDiscoveryProtocolNexusChatFederation
	discovery.Protocol = &protocol
	discovery.Versions = &[]string{"1"}
	discovery.ApiBase = new(base + "/federation/v1")
	discovery.ClientBase = &base
	encoded := KeyID(key)
	discovery.Keys = &[]api.FederationKey{{Keyid: encoded, Alg: api.FederationKeyAlgEd25519, PublicKey: encoded}}
	discovery.Voice = &api.FederationVoice{LivekitUrl: "wss://" + domain + "/livekit"}
}

// GetPushConfig answers GET /api/v1/push/config.
func (handler *Handler) GetPushConfig(ctx context.Context, _ api.GetPushConfigRequestObject) (api.GetPushConfigResponseObject, error) {
	config, err := handler.service.Config(ctx)
	if err != nil {
		return nil, err
	}
	response := api.GetPushConfig200JSONResponse{
		Mode: api.PushMode(config.Mode), InstancePushKey: config.PushKey, VapidPublicKey: config.VAPIDKey,
	}
	if config.RelayURL != "" {
		response.RelayUrl = &config.RelayURL
	}
	return response, nil
}

// SetPushRegistration answers PUT /api/v1/push/registration.
func (handler *Handler) SetPushRegistration(ctx context.Context, request api.SetPushRegistrationRequestObject) (api.SetPushRegistrationResponseObject, error) {
	me, err := device(ctx)
	if err != nil {
		return nil, err
	}
	registration, err := readRegistration(*request.Body)
	if err == nil {
		err = handler.service.Register(ctx, me, registration)
	}
	switch {
	case err == nil:
		return api.SetPushRegistration204Response{}, nil
	case errors.Is(err, ErrInvalidRegistration):
		return api.SetPushRegistration422JSONResponse{ValidationFailedJSONResponse: api.ValidationFailedJSONResponse(apiresponse.Error("invalid", err))}, nil
	case errors.Is(err, ErrUnavailable):
		return api.SetPushRegistration409JSONResponse(apiresponse.Error("push_unavailable", err)), nil
	}
	return nil, err
}

func readRegistration(body api.PushRegistration) (Registration, error) {
	registration := Registration{Kind: string(body.Kind)}
	registration.Handle = valueOf(body.Handle)
	registration.Endpoint = valueOf(body.Endpoint)
	var err error
	if registration.P256dh, err = base64.RawURLEncoding.DecodeString(valueOf(body.P256dh)); err != nil {
		return Registration{}, ErrInvalidRegistration
	}
	if registration.Auth, err = base64.RawURLEncoding.DecodeString(valueOf(body.Auth)); err != nil {
		return Registration{}, ErrInvalidRegistration
	}
	return registration, nil
}

func valueOf(pointer *string) string {
	if pointer == nil {
		return ""
	}
	return *pointer
}

// DeletePushRegistration answers DELETE /api/v1/push/registration.
func (handler *Handler) DeletePushRegistration(ctx context.Context, _ api.DeletePushRegistrationRequestObject) (api.DeletePushRegistrationResponseObject, error) {
	me, err := device(ctx)
	if err != nil {
		return nil, err
	}
	if err := handler.service.Unregister(ctx, me.SessionID); err != nil {
		return nil, err
	}
	return api.DeletePushRegistration204Response{}, nil
}
