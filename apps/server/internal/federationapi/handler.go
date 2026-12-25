package federationapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"github.com/google/uuid"

	accountsstore "github.com/aazam476/nexus-chat/apps/server/internal/accounts/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/federation"
	"github.com/aazam476/nexus-chat/apps/server/internal/identities"
	"github.com/aazam476/nexus-chat/apps/server/internal/keypackages"
)

// Prefix is where the federation API is served.
const Prefix = "/federation/v1"

// Verifier checks incoming requests; *federation.Verifier is one.
type Verifier interface {
	Verify(req *http.Request) (federation.Caller, error)
	// VerifyHead checks a request with a file, whose body then fails at its
	// end when it is not the one the sender signed.
	VerifyHead(req *http.Request) (federation.Caller, error)
}

// Users finds this instance's accounts by username.
type Users interface {
	GetUserByUsername(ctx context.Context, username string) (accountsstore.User, error)
}

// Identities reads published identities.
type Identities interface {
	Get(ctx context.Context, userID uuid.UUID) (identities.Identity, error)
}

// KeyPackages hands out key packages.
type KeyPackages interface {
	ClaimAs(ctx context.Context, claimer string, userID uuid.UUID) ([]keypackages.Claimed, error)
}

// Dependencies are what the federation API needs.
type Dependencies struct {
	Verifier    Verifier
	Users       Users
	Identities  Identities
	KeyPackages KeyPackages
	Remote      Remote
	Recipients  Recipients
	Events      Events
	// Relationships applies other instances' users' friend requests,
	// friendships and blocks towards this instance's users.
	Relationships Relationships
	// DirectMessages, Followers and Notices let other instances' users
	// start DMs with this instance's users.
	DirectMessages DirectMessages
	Followers      Followers
	Notices        Notices
	// Deletions drops the remote accounts of users deleted at home.
	Deletions Deletions
	Logger    *slog.Logger
}

// Handler serves the federation API.
type Handler struct {
	dependencies Dependencies
	mux          *http.ServeMux
	// api is this instance's own API, which act requests are served by.
	api http.Handler
}

type callerKey struct{}

// NewHandler returns the federation API's handler, which serves act
// requests through api, this instance's own API.
func NewHandler(dependencies Dependencies, api http.Handler) *Handler {
	handler := &Handler{dependencies: dependencies, mux: http.NewServeMux(), api: api}
	handler.mux.HandleFunc("POST "+actRoute, handler.act)
	handler.mux.HandleFunc("POST "+Prefix+"/events", handler.events)
	handler.mux.HandleFunc("GET "+Prefix+"/users/{name}", handler.profile)
	handler.mux.HandleFunc("GET "+Prefix+"/users/{name}/identity", handler.identity)
	handler.mux.HandleFunc("POST "+Prefix+"/users/{name}/key-packages:claim", handler.claim)
	handler.mux.HandleFunc("POST "+Prefix+"/users/{name}/relationship", handler.relationship)
	handler.mux.HandleFunc("POST "+Prefix+"/users/{name}/direct-messages", handler.directMessage)
	handler.mux.HandleFunc("POST "+Prefix+"/users/{name}/deleted", handler.deleted)
	return handler
}

// ServeHTTP verifies the request, then serves it.
func (handler *Handler) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	verify := handler.dependencies.Verifier.Verify
	if request.URL.Path == actRoute && sendsFile(request.URL.Query().Get(actMethod), ServedPath(request)) {
		verify = handler.dependencies.Verifier.VerifyHead
	}
	caller, err := verify(request)
	if err != nil {
		handler.refuse(writer, request, err)
		return
	}
	handler.mux.ServeHTTP(writer, request.WithContext(context.WithValue(request.Context(), callerKey{}, caller)))
}

// callerOf is the verified sender of a request ServeHTTP passed on.
func callerOf(request *http.Request) federation.Caller {
	caller, _ := request.Context().Value(callerKey{}).(federation.Caller)
	return caller
}

// refuse answers a request that failed verification.
func (handler *Handler) refuse(writer http.ResponseWriter, request *http.Request, err error) {
	switch {
	case errors.Is(err, federation.ErrDenied):
		writeError(writer, http.StatusForbidden, "federation_denied", "This instance does not federate with yours.")
	case errors.Is(err, federation.ErrBadActor):
		writeError(writer, http.StatusForbidden, "federation_bad_actor", "An instance can act only for its own users.")
	case errors.Is(err, federation.ErrUnauthenticated), errors.Is(err, federation.ErrReplayed):
		writeError(writer, http.StatusUnauthorized, "federation_unauthenticated", "The request is not signed by your instance, or was sent before.")
	default:
		handler.fail(writer, request, err)
	}
}

// fail answers an unexpected error.
func (handler *Handler) fail(writer http.ResponseWriter, request *http.Request, err error) {
	handler.dependencies.Logger.ErrorContext(request.Context(), "federation request failed",
		slog.String("path", request.URL.Path), slog.Any("error", err))
	writeError(writer, http.StatusInternalServerError, "internal_error", "Something went wrong on the server.")
}

func writeError(writer http.ResponseWriter, status int, code, message string) {
	writeJSON(writer, status, map[string]string{"code": code, "message": message})
}

func writeJSON(writer http.ResponseWriter, status int, body any) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	// The status line is sent, so a failed write cannot be reported.
	_ = json.NewEncoder(writer).Encode(body)
}
