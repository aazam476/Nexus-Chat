package federationapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"github.com/google/uuid"

	accountsstore "github.com/aazam476/nexus-chat/apps/server/internal/accounts/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/auth/session"
	sessionstore "github.com/aazam476/nexus-chat/apps/server/internal/auth/session/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/federation"
)

// ProxyPrefix is where devices reach servers hosted on other instances:
// /federated/{domain}/api/v1/... (ADR 0019).
const ProxyPrefix = "/federated/"

// Authenticator checks device session tokens; *session.Service is one.
type Authenticator interface {
	Authenticate(ctx context.Context, token string) (sessionstore.Session, error)
}

// Accounts finds this instance's users by ID.
type Accounts interface {
	GetUserByID(ctx context.Context, id uuid.UUID) (accountsstore.User, error)
}

// Sender sends signed requests to other instances; *federation.Client is one.
type Sender interface {
	Do(ctx context.Context, domain string, request federation.Request) (*http.Response, error)
}

// Proxy relays a device's API request to the instance hosting a server, as
// a signed act request for the device's user.
type Proxy struct {
	authenticator Authenticator
	accounts      Accounts
	sender        Sender
	logger        *slog.Logger
}

// NewProxy returns the relay.
func NewProxy(authenticator Authenticator, accounts Accounts, sender Sender, logger *slog.Logger) *Proxy {
	return &Proxy{authenticator: authenticator, accounts: accounts, sender: sender, logger: logger}
}

// ServeHTTP relays /federated/{domain}/api/v1/... for a signed-in device.
func (proxy *Proxy) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	domain, path, ok := strings.Cut(strings.TrimPrefix(request.URL.Path, ProxyPrefix), "/")
	path = "/" + path
	if !ok || !apiPath(path) || domain == "" {
		writeError(writer, http.StatusNotFound, "not_found", "Use /federated/{domain}/api/v1/...")
		return
	}
	user, device, ok := proxy.signedIn(writer, request)
	if !ok {
		return
	}
	if request.URL.RawQuery != "" {
		path += "?" + request.URL.RawQuery
	}
	body, err := io.ReadAll(request.Body)
	if err != nil {
		writeError(writer, http.StatusRequestEntityTooLarge, "request_too_large", "The request is too large.")
		return
	}
	query := url.Values{actMethod: {request.Method}, actPath: {path}, actDevice: {device.String()}}
	if contentType := request.Header.Get("Content-Type"); contentType != "" {
		query.Set(actContentType, contentType)
	}
	response, err := proxy.sender.Do(request.Context(), domain, federation.Request{
		Method: http.MethodPost, Path: "/act?" + query.Encode(), Actor: user.Username, Body: body,
	})
	if err != nil {
		proxy.unreachable(writer, request, domain, err)
		return
	}
	defer func() { _ = response.Body.Close() }()
	relay(writer, response)
}

// signedIn checks the device's session, answering 401 itself when there is none.
func (proxy *Proxy) signedIn(writer http.ResponseWriter, request *http.Request) (accountsstore.User, uuid.UUID, bool) {
	token, ok := session.BearerToken(request.Header.Get("Authorization"))
	if !ok {
		writeError(writer, http.StatusUnauthorized, "unauthorized", "Log in to do this.")
		return accountsstore.User{}, uuid.Nil, false
	}
	found, err := proxy.authenticator.Authenticate(request.Context(), token)
	if errors.Is(err, session.ErrInvalidSession) {
		writeError(writer, http.StatusUnauthorized, "unauthorized", "Log in to do this.")
		return accountsstore.User{}, uuid.Nil, false
	}
	var user accountsstore.User
	if err == nil {
		user, err = proxy.accounts.GetUserByID(request.Context(), found.UserID)
	}
	if err != nil {
		proxy.logger.ErrorContext(request.Context(), "federated request failed", slog.Any("error", err))
		writeError(writer, http.StatusInternalServerError, "internal_error", "Something went wrong on the server.")
		return accountsstore.User{}, uuid.Nil, false
	}
	return user, found.ID, true
}

// unreachable answers when the other instance could not be asked.
func (proxy *Proxy) unreachable(writer http.ResponseWriter, request *http.Request, domain string, err error) {
	switch {
	case errors.Is(err, federation.ErrDenied):
		writeError(writer, http.StatusForbidden, "federation_denied", "This instance does not federate with "+domain+".")
	case errors.Is(err, federation.ErrNoDomain):
		writeError(writer, http.StatusConflict, "federation_unavailable", "This instance needs a domain before it can federate.")
	default:
		proxy.logger.WarnContext(request.Context(), "another instance did not answer",
			slog.String("domain", domain), slog.Any("error", err))
		writeError(writer, http.StatusBadGateway, "instance_unreachable", domain+" did not answer.")
	}
}

// relay copies the other instance's answer to the device.
func relay(writer http.ResponseWriter, response *http.Response) {
	for _, header := range []string{"Content-Type", "Content-Disposition", "Cache-Control", "Retry-After"} {
		if value := response.Header.Get(header); value != "" {
			writer.Header().Set(header, value)
		}
	}
	writer.WriteHeader(response.StatusCode)
	// The status line is sent; a broken copy cannot be reported.
	_, _ = io.Copy(writer, response.Body)
}
