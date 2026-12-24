package httpserver

import (
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/aazam476/nexus-chat/apps/server/internal/accountdeletion"
	"github.com/aazam476/nexus-chat/apps/server/internal/accounts"
	"github.com/aazam476/nexus-chat/apps/server/internal/admin"
	"github.com/aazam476/nexus-chat/apps/server/internal/api"
	"github.com/aazam476/nexus-chat/apps/server/internal/attachments"
	"github.com/aazam476/nexus-chat/apps/server/internal/auth"
	"github.com/aazam476/nexus-chat/apps/server/internal/auth/oidc"
	"github.com/aazam476/nexus-chat/apps/server/internal/config"
	"github.com/aazam476/nexus-chat/apps/server/internal/conversations"
	"github.com/aazam476/nexus-chat/apps/server/internal/delivery"
	"github.com/aazam476/nexus-chat/apps/server/internal/federationapi"
	"github.com/aazam476/nexus-chat/apps/server/internal/health"
	"github.com/aazam476/nexus-chat/apps/server/internal/identities"
	"github.com/aazam476/nexus-chat/apps/server/internal/instanceadmin"
	"github.com/aazam476/nexus-chat/apps/server/internal/instanceconfig"
	"github.com/aazam476/nexus-chat/apps/server/internal/keybackup"
	"github.com/aazam476/nexus-chat/apps/server/internal/keypackages"
	"github.com/aazam476/nexus-chat/apps/server/internal/linkpreview"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/clientip"
	"github.com/aazam476/nexus-chat/apps/server/internal/profiles"
	"github.com/aazam476/nexus-chat/apps/server/internal/push"
	"github.com/aazam476/nexus-chat/apps/server/internal/registration"
	"github.com/aazam476/nexus-chat/apps/server/internal/reports"
	"github.com/aazam476/nexus-chat/apps/server/internal/servers"
	"github.com/aazam476/nexus-chat/apps/server/internal/setup"
	"github.com/aazam476/nexus-chat/apps/server/internal/social"
	"github.com/aazam476/nexus-chat/apps/server/internal/voice"
)

// Features holds the handler of every API feature.
type Features struct {
	Accounts      *accounts.Handler
	Admin         *admin.Handler
	Deletion      *accountdeletion.Handler
	Auth          *auth.Handler
	Conversations *conversations.Handler
	Delivery      *delivery.Handler
	Attachments   *attachments.Handler
	LinkPreviews  *linkpreview.Handler
	Health        *health.Handler
	Identities    *identities.Handler
	Instance      *instanceconfig.Handler
	InstanceAdmin *instanceadmin.Handler
	KeyBackup     *keybackup.Handler
	KeyPackages   *keypackages.Handler
	OIDC          *oidc.Handler
	Profiles      *profiles.Handler
	Push          *push.Handler
	Registration  *registration.Handler
	Reports       *reports.Handler
	Servers       *servers.Handler
	Setup         *setup.Handler
	Social        *social.Handler
	Voice         *voice.Handler
	Instances     *federationapi.InstancesHandler
}

// Options configures NewHandler.
type Options struct {
	Logger         *slog.Logger
	TrustedProxies config.TrustedProxies
	// Authenticator checks the session token of protected operations.
	Authenticator Authenticator
	// Gateway serves the WebSocket at /api/v1/gateway, which is not part
	// of the OpenAPI contract (docs/realtime-protocol.md is its contract).
	Gateway http.Handler
	// WebClient serves the web app at every path the API does not use; nil
	// when the server runs without the web build.
	WebClient http.Handler
	// LiveKit forwards /livekit/... to LiveKit's signalling server; nil
	// leaves the path to the web app.
	LiveKit http.Handler
	// Federation builds the handler of /federation/v1, for other
	// instances, from this API, which serves their act requests; nil
	// serves nothing there.
	Federation func(api http.Handler) http.Handler
	// FederatedProxy relays devices' requests at /federated/{domain}/ to
	// other instances; nil serves nothing there.
	FederatedProxy http.Handler
}

// Every feature's handler type is called Handler, and two embedded fields
// cannot share a name. These aliases give each one its own field name.
type (
	accountsHandler      = accounts.Handler
	adminHandler         = admin.Handler
	attachmentsHandler   = attachments.Handler
	authHandler          = auth.Handler
	conversationsHandler = conversations.Handler
	deliveryHandler      = delivery.Handler
	healthHandler        = health.Handler
	identitiesHandler    = identities.Handler
	instanceHandler      = instanceconfig.Handler
	instanceAdminHandler = instanceadmin.Handler
	deletionHandler      = accountdeletion.Handler
	keyBackupHandler     = keybackup.Handler
	keyPackagesHandler   = keypackages.Handler
	linkPreviewHandler   = linkpreview.Handler
	oidcHandler          = oidc.Handler
	profilesHandler      = profiles.Handler
	pushHandler          = push.Handler
	registrationHandler  = registration.Handler
	reportsHandler       = reports.Handler
	serversHandler       = servers.Handler
	setupHandler         = setup.Handler
	socialHandler        = social.Handler
	voiceHandler         = voice.Handler
	instancesHandler     = federationapi.InstancesHandler
)

// handlers combines the feature handlers into one value that implements
// api.StrictServerInterface. Each embedded handler supplies the methods for
// its own operations; the compiler reports any operation nobody implements.
type handlers struct {
	*accountsHandler
	*adminHandler
	*attachmentsHandler
	*authHandler
	*conversationsHandler
	*deletionHandler
	*deliveryHandler
	*healthHandler
	*identitiesHandler
	*instanceHandler
	*instanceAdminHandler
	*keyBackupHandler
	*keyPackagesHandler
	*linkPreviewHandler
	*oidcHandler
	*profilesHandler
	*pushHandler
	*registrationHandler
	*reportsHandler
	*serversHandler
	*setupHandler
	*socialHandler
	*voiceHandler
	*instancesHandler
}

// Compile-time check that every OpenAPI operation has an implementation.
var _ api.StrictServerInterface = handlers{}

// NewHandler returns the server's complete HTTP handler.
func NewHandler(features Features, options Options) http.Handler {
	errorHandlers := errorResponder{logger: options.Logger}
	strict := api.NewStrictHandlerWithOptions(
		handlers{
			accountsHandler: features.Accounts, adminHandler: features.Admin, authHandler: features.Auth,
			healthHandler: features.Health, identitiesHandler: features.Identities, instanceHandler: features.Instance, keyBackupHandler: features.KeyBackup,
			keyPackagesHandler:  features.KeyPackages,
			oidcHandler:         features.OIDC,
			profilesHandler:     features.Profiles,
			registrationHandler: features.Registration, setupHandler: features.Setup, serversHandler: features.Servers,
			socialHandler: features.Social, conversationsHandler: features.Conversations, deliveryHandler: features.Delivery,
			attachmentsHandler: features.Attachments, linkPreviewHandler: features.LinkPreviews, reportsHandler: features.Reports,
			instanceAdminHandler: features.InstanceAdmin, pushHandler: features.Push, voiceHandler: features.Voice,
			instancesHandler: features.Instances, deletionHandler: features.Deletion,
		},
		[]api.StrictMiddlewareFunc{requireSession(options.Authenticator, options.Logger)},
		api.StrictHTTPServerOptions{
			RequestErrorHandlerFunc:  errorHandlers.badRequest,
			ResponseErrorHandlerFunc: errorHandlers.internalError,
		})
	mux := http.NewServeMux()
	if options.Gateway != nil {
		mux.Handle("GET /api/v1/gateway", options.Gateway)
	}
	if options.WebClient != nil {
		mux.Handle("GET /", options.WebClient)
	}
	if options.LiveKit != nil {
		// GET only: LiveKit's signalling is a WebSocket and a validation
		// request, and a method-less pattern would clash with the web
		// client's "GET /".
		mux.Handle("GET "+voice.LiveKitPath+"/", options.LiveKit)
	}
	routes := api.HandlerFromMux(strict, mux)
	mountFederation(mux, routes, options)
	withMiddleware := clientip.Middleware(options.TrustedProxies, securityHeaders(allowCrossOrigin(limitRequestBodies(routes))))
	return recoverPanics(logRequests(withMiddleware, options.Logger), options.Logger)
}

// mountFederation adds the federation API and the relay to other instances.
// Their patterns name methods, like /livekit, so they do not clash with the
// web client's "GET /".
func mountFederation(mux *http.ServeMux, routes http.Handler, options Options) {
	if options.Federation != nil {
		federationAPI := options.Federation(routes)
		mux.Handle("GET /federation/v1/", federationAPI)
		mux.Handle("POST /federation/v1/", federationAPI)
	}
	if options.FederatedProxy != nil {
		for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete} {
			mux.Handle(method+" /federated/", options.FederatedProxy)
		}
	}
}

// errorResponder writes the JSON error bodies the OpenAPI contract
// promises for malformed requests and unexpected failures.
type errorResponder struct {
	logger *slog.Logger
}

// badRequest is called when a request body cannot be decoded.
func (responder errorResponder) badRequest(writer http.ResponseWriter, _ *http.Request, err error) {
	writeError(writer, http.StatusBadRequest, api.Error{Code: "bad_request", Message: err.Error()})
}

// internalError is called when a handler returns an error. The details go
// to the log only; clients get a generic message.
func (responder errorResponder) internalError(writer http.ResponseWriter, request *http.Request, err error) {
	responder.logger.ErrorContext(request.Context(), "request failed",
		slog.String("path", request.URL.Path), slog.Any("error", err))
	writeError(writer, http.StatusInternalServerError, api.Error{Code: "internal_error", Message: "Something went wrong on the server."})
}

func writeError(writer http.ResponseWriter, status int, body api.Error) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	// The status line is already sent, so a failed write cannot be
	// reported to the client.
	_ = json.NewEncoder(writer).Encode(body)
}

// NewServer returns an *http.Server with timeouts suitable for the public
// internet. Without them, slow clients could hold connections open forever.
func NewServer(address string, handler http.Handler, logger *slog.Logger) *http.Server {
	return &http.Server{
		Addr:              address,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		ErrorLog:          slog.NewLogLogger(logger.Handler(), slog.LevelWarn),
	}
}
