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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aazam476/nexus-chat/apps/server/internal/federation"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/clock"
)

// roundTrip records the request it is given and answers it.
type roundTrip struct{ got *http.Request }

func (r *roundTrip) RoundTrip(request *http.Request) (*http.Response, error) {
	r.got = request
	return &http.Response{
		StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"text/plain"}},
		Body: io.NopCloser(strings.NewReader("ok from livekit")), Request: request,
	}, nil
}

type mediaPeers struct {
	trip   *roundTrip
	denied map[string]error
}

func (m mediaPeers) Check(_ context.Context, domain string) error { return m.denied[domain] }

func (m mediaPeers) Transport() http.RoundTripper { return m.trip }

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

	assert.Equal(t, http.StatusForbidden, serveMedia(proxy, http.MethodGet, "/federated/blocked.example/livekit/rtc/v1").Code)
	assert.Equal(t, http.StatusServiceUnavailable, serveMedia(proxy, http.MethodGet, "/federated/unset.example/livekit/rtc").Code)
	assert.Equal(t, http.StatusNotFound, serveMedia(proxy, http.MethodPost, "/federated/other.example/livekit/rtc/v1").Code)
	for _, path := range []string{"/livekit/twirp/x", "/livekit/rtc/../twirp", "/livekit/rtcx", "/livekit/rtc//v1", "/livekit/rtc/%2e", "/livekit/rtc/%2fv1"} {
		assert.Equal(t, http.StatusNotFound, serveMedia(proxy, http.MethodGet, "/federated/other.example"+path).Code, path)
	}
	assert.Nil(t, trip.got, "nothing was relayed")
	assert.Equal(t, http.StatusNotFound,
		serveMedia(newMediaProxy(nil), http.MethodGet, "/federated/other.example/livekit/rtc/v1").Code)
}

func TestTheProxyReportsALiveKitItCannotReach(t *testing.T) {
	proxy := newMediaProxy(mediaPeers{trip: nil})
	proxy.dependencies.Media = failingMedia{}

	assert.Equal(t, http.StatusBadGateway, serveMedia(proxy, http.MethodGet, "/federated/other.example/livekit/rtc/v1").Code)
}

type failingMedia struct{}

func (failingMedia) Check(context.Context, string) error { return nil }

func (failingMedia) Transport() http.RoundTripper { return failingTrip{} }

type failingTrip struct{}

func (failingTrip) RoundTrip(*http.Request) (*http.Response, error) { return nil, io.ErrUnexpectedEOF }
