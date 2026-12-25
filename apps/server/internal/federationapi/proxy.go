package federationapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"

	accountsstore "github.com/aazam476/nexus-chat/apps/server/internal/accounts/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/auth/session"
	sessionstore "github.com/aazam476/nexus-chat/apps/server/internal/auth/session/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/federation"
	eventsstore "github.com/aazam476/nexus-chat/apps/server/internal/federationevents/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/clock"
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

// Sender sends signed requests to other instances and passes their answers
// on as they arrive; *federation.Client is one.
type Sender interface {
	Stream(ctx context.Context, domain string, request federation.Request) (*http.Response, error)
}

// Instances records which instances local users use servers on.
type Instances interface {
	RecordUserInstance(ctx context.Context, arg eventsstore.RecordUserInstanceParams) error
}

// ProxyDependencies are what the relay needs.
type ProxyDependencies struct {
	Authenticator Authenticator
	Accounts      Accounts
	Sender        Sender
	Instances     Instances
	// Files passes on the files devices send.
	Files  Files
	Clock  clock.Clock
	Logger *slog.Logger
	// Media relays LiveKit signalling to other instances; nil turns it off.
	Media MediaPeers
}

// Proxy relays a device's API request to the instance hosting a server, as
// a signed act request for the device's user.
type Proxy struct {
	dependencies ProxyDependencies
	mutex        sync.Mutex
	// recorded is when each user and instance was last written, so busy
	// clients do not write on every request.
	recorded map[string]time.Time
}

// recordEvery is how often a user's use of an instance is written.
const recordEvery = time.Hour

// NewProxy returns the relay.
func NewProxy(dependencies ProxyDependencies) *Proxy {
	return &Proxy{dependencies: dependencies, recorded: map[string]time.Time{}}
}

// ServeHTTP relays /federated/{domain}/api/v1/... for a signed-in device,
// and /federated/{domain}/livekit/rtc... (relayLiveKit).
func (proxy *Proxy) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	domain, path, ok := strings.Cut(strings.TrimPrefix(request.URL.Path, ProxyPrefix), "/")
	path = "/" + path
	switch {
	case ok && domain != "" && liveKitPath(path):
		proxy.relayLiveKit(writer, request, domain, path)
	case !ok || !apiPath(path) || domain == "":
		writeError(writer, http.StatusNotFound, "not_found", "Use /federated/{domain}/api/v1/...")
	default:
		proxy.relayAPI(writer, request, domain, path)
	}
}

// relayAPI sends a device's API request to domain as an act request.
func (proxy *Proxy) relayAPI(writer http.ResponseWriter, request *http.Request, domain, path string) {
	user, device, ok := proxy.signedIn(writer, request)
	if !ok {
		return
	}
	if request.URL.RawQuery != "" {
		path += "?" + request.URL.RawQuery
	}
	query := url.Values{actMethod: {request.Method}, actPath: {path}, actDevice: {device.String()}}
	if contentType := request.Header.Get("Content-Type"); contentType != "" {
		query.Set(actContentType, contentType)
	}
	acting := federation.Request{Method: http.MethodPost, Path: "/act?" + query.Encode(), Actor: user.Username}
	done, ok := proxy.takeBody(writer, request, user.ID, &acting)
	if !ok {
		return
	}
	defer done()
	response, err := proxy.dependencies.Sender.Stream(request.Context(), domain, acting)
	if err != nil {
		proxy.unreachable(writer, request, domain, err)
		return
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode/100 == 2 {
		proxy.record(request.Context(), user.ID, domain)
	}
	relay(writer, response)
}

// takeBody makes the device's request's body acting's, answering itself
// when it cannot. The caller calls the returned function when done with it.
func (proxy *Proxy) takeBody(
	writer http.ResponseWriter, request *http.Request, userID uuid.UUID, acting *federation.Request,
) (func(), bool) {
	if sendsFile(request.Method, ServedPath(request)) {
		file, remove := proxy.receive(writer, request, userID)
		acting.File = file
		return remove, file != nil
	}
	body, err := io.ReadAll(request.Body)
	if err != nil {
		writeError(writer, http.StatusRequestEntityTooLarge, "request_too_large", "The request is too large.")
		return nil, false
	}
	acting.Body = body
	return func() {}, true
}

// record notes that userID uses a server on domain, so domain's events
// reach the user and their devices know to follow it.
func (proxy *Proxy) record(ctx context.Context, userID uuid.UUID, domain string) {
	key, now := userID.String()+" "+domain, proxy.dependencies.Clock.Now()
	proxy.mutex.Lock()
	fresh := now.Sub(proxy.recorded[key]) < recordEvery
	if !fresh {
		proxy.recorded[key] = now
	}
	proxy.mutex.Unlock()
	if fresh {
		return
	}
	err := proxy.dependencies.Instances.RecordUserInstance(ctx, eventsstore.RecordUserInstanceParams{UserID: userID, Domain: domain, Now: now})
	if err != nil {
		proxy.dependencies.Logger.ErrorContext(ctx, "recording a federated instance", slog.Any("error", err))
	}
}

// signedIn checks the device's session, answering 401 itself when there is none.
func (proxy *Proxy) signedIn(writer http.ResponseWriter, request *http.Request) (accountsstore.User, uuid.UUID, bool) {
	token, ok := session.BearerToken(request.Header.Get("Authorization"))
	if !ok {
		writeError(writer, http.StatusUnauthorized, "unauthorized", "Log in to do this.")
		return accountsstore.User{}, uuid.Nil, false
	}
	found, err := proxy.dependencies.Authenticator.Authenticate(request.Context(), token)
	if errors.Is(err, session.ErrInvalidSession) {
		writeError(writer, http.StatusUnauthorized, "unauthorized", "Log in to do this.")
		return accountsstore.User{}, uuid.Nil, false
	}
	var user accountsstore.User
	if err == nil {
		user, err = proxy.dependencies.Accounts.GetUserByID(request.Context(), found.UserID)
	}
	if err != nil {
		proxy.fail(writer, request, err)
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
		proxy.dependencies.Logger.WarnContext(request.Context(), "another instance did not answer",
			slog.String("domain", domain), slog.Any("error", err))
		writeError(writer, http.StatusBadGateway, "instance_unreachable", domain+" did not answer.")
	}
}

// relay copies the other instance's answer to the device. An answer that
// breaks off midway breaks the device's connection off too: ending it
// normally would pass off what arrived as all of it.
func relay(writer http.ResponseWriter, response *http.Response) {
	headers := writer.Header()
	for _, header := range []string{"Content-Type", "Content-Disposition", "Cache-Control", "Retry-After"} {
		if value := response.Header.Get(header); value != "" {
			headers.Set(header, value)
		}
	}
	if response.ContentLength > 0 {
		headers.Set("Content-Length", strconv.FormatInt(response.ContentLength, 10))
	}
	headers.Set("Content-Security-Policy", foreignContentPolicy)
	writer.WriteHeader(response.StatusCode)
	if _, err := io.Copy(writer, response.Body); err != nil {
		panic(http.ErrAbortHandler) // how net/http is told to break off
	}
}
