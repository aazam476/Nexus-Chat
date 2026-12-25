package federationapi

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/google/uuid"

	"github.com/aazam476/nexus-chat/apps/server/internal/auth/session"
	"github.com/aazam476/nexus-chat/apps/server/internal/federation"
	"github.com/aazam476/nexus-chat/apps/server/internal/remoteusers"
)

// Remote finds or creates the accounts of other instances' users; *remoteusers.Service is one.
type Remote interface {
	Resolve(ctx context.Context, domain, name string) (uuid.UUID, error)
}

// The act request's query parameters (ADR 0019). They are in the signed
// query, so a relay cannot change which request is made.
const (
	actMethod      = "method"
	actPath        = "path"
	actDevice      = "device"
	actContentType = "content_type"
)

// actRoute is where act requests are sent.
const actRoute = Prefix + "/act"

// actMethodAllowed reports whether method is one the API uses.
func actMethodAllowed(method string) bool {
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
		return true
	default:
		return false
	}
}

// act answers POST /act: another instance makes a request for one of its
// users, which this instance's API serves as that user's remote account.
// The body is the inner request's body; the answer is the inner response.
func (handler *Handler) act(writer http.ResponseWriter, request *http.Request) {
	caller := callerOf(request)
	query := request.URL.Query()
	method, path := query.Get(actMethod), query.Get(actPath)
	device, err := uuid.Parse(query.Get(actDevice))
	if caller.Actor == "" || !actMethodAllowed(method) || !apiPath(path) || err != nil {
		writeError(writer, http.StatusBadRequest, "bad_act", "An act request names a user, a method, an /api/v1 path and a device.")
		return
	}
	account, ok := handler.remoteAccount(writer, request, caller)
	if !ok {
		return
	}
	ctx := session.WithFederated(request.Context(), session.Principal{UserID: account, SessionID: device})
	// The inner request is served in this process, never sent anywhere.
	inner, err := http.NewRequestWithContext(ctx, method, path, request.Body) //nolint:gosec // not a network request
	if err != nil {
		writeError(writer, http.StatusBadRequest, "bad_act", "The act path is not a valid URL.")
		return
	}
	if contentType := query.Get(actContentType); contentType != "" {
		inner.Header.Set("Content-Type", contentType)
	}
	inner.RemoteAddr = request.RemoteAddr
	handler.api.ServeHTTP(writer, inner)
}

// remoteAccount finds the caller's user's account here, made from their
// home's profile when new, answering itself when it cannot.
func (handler *Handler) remoteAccount(writer http.ResponseWriter, request *http.Request, caller federation.Caller) (uuid.UUID, bool) {
	account, err := handler.dependencies.Remote.Resolve(request.Context(), caller.Domain, caller.Actor)
	switch {
	case errors.Is(err, remoteusers.ErrNotFound):
		writeError(writer, http.StatusNotFound, "user_not_found", "Your instance has no such user.")
	case errors.Is(err, remoteusers.ErrHomeFailed):
		writeError(writer, http.StatusBadGateway, "home_unreachable", "Your instance did not answer for the user.")
	case err != nil:
		handler.fail(writer, request, err)
	default:
		return account, true
	}
	return uuid.Nil, false
}

// apiPath reports whether path is an API path a federated request may
// name: under /api/v1, not the gateway, and with nothing that could climb
// out of it.
func apiPath(path string) bool {
	route, _, _ := strings.Cut(path, "?")
	return strings.HasPrefix(route, "/api/v1/") && !strings.HasPrefix(route, "/api/v1/gateway") &&
		!strings.Contains(route, "..") && !strings.Contains(route, "//") && !strings.ContainsAny(route, "#\\%")
}
