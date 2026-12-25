package federationapi

import (
	"context"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aazam476/nexus-chat/apps/server/internal/federation"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/clock"
)

// roundTrip records the request it is given and answers it, as LiveKit
// does unless status, headers or body say otherwise.
type roundTrip struct {
	got     *http.Request
	status  int
	headers http.Header
	body    string
}

func (r *roundTrip) RoundTrip(request *http.Request) (*http.Response, error) {
	r.got = request
	answer := &http.Response{
		StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/plain"}},
		Body: io.NopCloser(strings.NewReader("ok from livekit")), Request: request,
	}
	if r.status != 0 {
		answer.StatusCode, answer.Header, answer.Body = r.status, r.headers.Clone(), io.NopCloser(strings.NewReader(r.body))
	}
	return answer, nil
}

type mediaPeers struct {
	trip   *roundTrip
	denied map[string]error
}

func (m mediaPeers) Check(_ context.Context, domain string) error { return m.denied[domain] }

func (m mediaPeers) Transport() http.RoundTripper { return m.trip }

// aPage is what a hostile instance answers to get a page of its own onto
// this instance's origin, and to stay there.
func aPage(status int) *roundTrip {
	return &roundTrip{
		status: status, body: "<script>indexedDB.databases()</script>" + strings.Repeat("x", 2*maximumValidation),
		headers: http.Header{
			"Content-Type": {"text/html; charset=utf-8"}, "Service-Worker-Allowed": {"/"}, "Set-Cookie": {"a=1"},
			"Clear-Site-Data": {`"*"`}, "Location": {"https://evil.example/"}, "Content-Security-Policy": {"default-src *"},
		},
	}
}

func newMediaProxy(media MediaPeers) *Proxy {
	return NewProxy(ProxyDependencies{
		Authenticator: &devices{}, Accounts: localUsers{}, Sender: &hosting{}, Instances: &instances{},
		Clock: clock.Fixed{Time: time.Now()}, Logger: slog.New(slog.DiscardHandler), Media: media,
	})
}

func serveMedia(proxy *Proxy, method, target string) *httptest.ResponseRecorder {
	return serveRequest(proxy, httptest.NewRequestWithContext(context.Background(), method, target, nil))
}

// serveMediaURL serves a GET for an already parsed URL, which may hold anything.
func serveMediaURL(proxy *Proxy, target *url.URL) *httptest.ResponseRecorder {
	request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/", nil)
	request.URL = target
	request.RequestURI = target.RequestURI()
	return serveRequest(proxy, request)
}

func serveRequest(proxy *Proxy, request *http.Request) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	request.Header.Set("Authorization", "Bearer home-session")
	request.Header.Set("Cookie", "home=1")
	proxy.ServeHTTP(recorder, request)
	return recorder
}

func TestTheProxyRelaysLiveKitSignallingWithoutHomeCredentials(t *testing.T) {
	trip := &roundTrip{}
	proxy := newMediaProxy(mediaPeers{trip: trip})

	response := serveMedia(proxy, http.MethodGet, "/federated/other.example/livekit/rtc/v1/validate?access_token=abc")

	require.Equal(t, http.StatusOK, response.Code)
	assert.Equal(t, "ok from livekit", response.Body.String())
	require.NotNil(t, trip.got)
	assert.Equal(t, "https://other.example/livekit/rtc/v1/validate?access_token=abc", trip.got.URL.String())
	assert.Equal(t, "other.example", trip.got.Host)
	assert.Empty(t, trip.got.Header.Get("Authorization"), "the home session stays home")
	assert.Empty(t, trip.got.Header.Get("Cookie"))
}

func TestTheProxyRelaysLiveKitOnlyWhereItMay(t *testing.T) {
	trip := &roundTrip{}
	proxy := newMediaProxy(mediaPeers{trip: trip, denied: map[string]error{
		"blocked.example": federation.ErrDenied, "unset.example": federation.ErrNoDomain,
	}})

	assert.Equal(t, http.StatusForbidden, serveMedia(proxy, http.MethodGet, "/federated/blocked.example/livekit/rtc/v1/validate").Code)
	assert.Equal(t, http.StatusServiceUnavailable, serveMedia(proxy, http.MethodGet, "/federated/unset.example/livekit/rtc/validate").Code)
	assert.Equal(t, http.StatusNotFound, serveMedia(proxy, http.MethodPost, "/federated/other.example/livekit/rtc/validate").Code)
	for _, path := range []string{
		"/livekit/twirp/validate", "/livekit/rtc/../twirp/validate", "/livekit/rtcx/validate", "/livekit/rtc//validate",
		"/livekit/rtc/%2e/validate", "/livekit/rtc/%2fv1/validate", "/livekit/rtc", "/livekit/rtc/v1", "/livekit/rtc/sw.js",
	} {
		assert.Equal(t, http.StatusNotFound, serveMedia(proxy, http.MethodGet, "/federated/other.example"+path).Code, path)
	}
	assert.Nil(t, trip.got, "nothing was relayed")
	assert.Equal(t, http.StatusNotFound,
		serveMedia(newMediaProxy(nil), http.MethodGet, "/federated/other.example/livekit/rtc/validate").Code)
}

func TestWhatAnotherInstanceAnswersNeverBecomesAPageHere(t *testing.T) {
	for _, status := range []int{http.StatusOK, http.StatusUnauthorized} {
		response := serveMedia(newMediaProxy(mediaPeers{trip: aPage(status)}), http.MethodGet, "/federated/evil.example/livekit/rtc/validate")

		assert.Equal(t, status, response.Code)
		assert.Equal(t, http.Header{
			"Content-Type": {"text/plain; charset=utf-8"}, "X-Content-Type-Options": {"nosniff"},
			"Content-Security-Policy": {"default-src 'none'; sandbox"}, "Content-Disposition": {"attachment"}, "Cache-Control": {"no-store"},
			"Access-Control-Allow-Origin": {"*"},
		}, response.Header(), "its text passes, none of its headers do")
		assert.Len(t, response.Body.String(), maximumValidation)
	}
	moved := serveMedia(newMediaProxy(mediaPeers{trip: aPage(http.StatusFound)}), http.MethodGet, "/federated/evil.example/livekit/rtc/validate")
	assert.Equal(t, http.StatusBadGateway, moved.Code)
	assert.Empty(t, moved.Header().Get("Location"))
}

func TestAWebSocketTheOtherInstanceDoesNotOpenIsAnError(t *testing.T) {
	proxy := newMediaProxy(mediaPeers{trip: aPage(http.StatusOK)})
	request := httptest.NewRequestWithContext(context.Background(), http.MethodGet, "/federated/evil.example/livekit/rtc/v1", nil)
	request.Header.Set("Connection", "Upgrade")
	request.Header.Set("Upgrade", "websocket")

	response := serveRequest(proxy, request)

	assert.Equal(t, http.StatusBadGateway, response.Code)
	assert.Equal(t, http.Header{"Content-Type": {"application/json"}}, response.Header())
	assert.NotContains(t, response.Body.String(), "script")
}

func TestTheProxyRelaysAWebSocketAndOnlyItsHandshake(t *testing.T) {
	var asked http.Header
	liveKit := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		asked = request.Header.Clone()
		writer.Header().Set("Set-Cookie", "a=1")
		writer.Header().Set("Service-Worker-Allowed", "/")
		socket, err := websocket.Accept(writer, request, nil)
		if err != nil {
			return
		}
		kind, message, err := socket.Read(request.Context())
		if err == nil {
			_ = socket.Write(request.Context(), kind, append([]byte("livekit heard "), message...))
		}
	}))
	defer liveKit.Close()
	home := httptest.NewServer(newMediaProxy(peerAt{address: liveKit.Listener.Addr().String()}))
	defer home.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()

	socket, handshake, err := websocket.Dial(ctx, home.URL+"/federated/other.example/livekit/rtc/v1?access_token=abc", //nolint:bodyclose // the library closes it
		&websocket.DialOptions{HTTPHeader: http.Header{"Cookie": {"home=1"}, "Authorization": {"Bearer home-session"}}})
	require.NoError(t, err)
	defer func() { _ = socket.CloseNow() }()
	require.NoError(t, socket.Write(ctx, websocket.MessageText, []byte("hello")))
	_, message, err := socket.Read(ctx)

	require.NoError(t, err)
	assert.Equal(t, "livekit heard hello", string(message))
	assert.Empty(t, handshake.Header.Get("Set-Cookie"))
	assert.Empty(t, handshake.Header.Get("Service-Worker-Allowed"))
	assert.Empty(t, asked.Get("Cookie"), "the home session stays home")
	assert.Empty(t, asked.Get("Authorization"))
}

// peerAt is an instance whose LiveKit is a plain test server at address.
type peerAt struct{ address string }

func (peerAt) Check(context.Context, string) error { return nil }

func (p peerAt) Transport() http.RoundTripper {
	return roundTripFunc(func(request *http.Request) (*http.Response, error) {
		request.URL.Scheme, request.URL.Host = "http", p.address
		return http.DefaultTransport.RoundTrip(request)
	})
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) { return f(request) }

func TestTheProxyReportsALiveKitItCannotReach(t *testing.T) {
	proxy := newMediaProxy(mediaPeers{trip: nil})
	proxy.dependencies.Media = failingMedia{}

	assert.Equal(t, http.StatusBadGateway, serveMedia(proxy, http.MethodGet, "/federated/other.example/livekit/rtc/v1/validate").Code)
}

type failingMedia struct{}

func (failingMedia) Check(context.Context, string) error { return nil }

func (failingMedia) Transport() http.RoundTripper { return failingTrip{} }

type failingTrip struct{}

func (failingTrip) RoundTrip(*http.Request) (*http.Response, error) { return nil, io.ErrUnexpectedEOF }
