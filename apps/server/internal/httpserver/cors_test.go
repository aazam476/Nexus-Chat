package httpserver

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestCrossOriginRequestsGetNoCredentials(t *testing.T) {
	handler := allowCrossOrigin(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) { writer.WriteHeader(http.StatusTeapot) }))
	request := func(method string, path string, headers map[string]string) *httptest.ResponseRecorder {
		recorder := httptest.NewRecorder()
		incoming := httptest.NewRequestWithContext(t.Context(), method, path, nil)
		for name, value := range headers {
			incoming.Header.Set(name, value)
		}
		handler.ServeHTTP(recorder, incoming)
		return recorder
	}

	preflight := request(http.MethodOptions, "/api/v1/users/me", map[string]string{"Origin": "app://nexus-chat", "Access-Control-Request-Method": "GET"})
	assert.Equal(t, http.StatusNoContent, preflight.Code)
	assert.Equal(t, "app://nexus-chat", preflight.Header().Get("Access-Control-Allow-Origin"))
	assert.Contains(t, preflight.Header().Get("Access-Control-Allow-Headers"), "Authorization")
	assert.Empty(t, preflight.Header().Get("Access-Control-Allow-Credentials"), "cookies are never allowed")

	relayed := request(http.MethodOptions, "/federated/other.example/api/v1/servers",
		map[string]string{"Origin": "app://nexus-chat", "Access-Control-Request-Method": "GET"})
	assert.Equal(t, http.StatusNoContent, relayed.Code, "the desktop app uses servers on other instances too")
	assert.Equal(t, "app://nexus-chat", relayed.Header().Get("Access-Control-Allow-Origin"))

	call := request(http.MethodGet, "/api/v1/instance", map[string]string{"Origin": "app://nexus-chat"})
	assert.Equal(t, http.StatusTeapot, call.Code)
	assert.Equal(t, "app://nexus-chat", call.Header().Get("Access-Control-Allow-Origin"))
	assert.Equal(t, "Retry-After", call.Header().Get("Access-Control-Expose-Headers"))

	sameOrigin := request(http.MethodGet, "/api/v1/instance", nil)
	assert.Empty(t, sameOrigin.Header().Get("Access-Control-Allow-Origin"))
	for _, path := range []string{"/login", "/federated/other.example/livekit/rtc/validate", "/federation/v1/act?path=/api/v1/servers"} {
		other := request(http.MethodGet, path, map[string]string{"Origin": "https://evil.example"})
		assert.Empty(t, other.Header().Get("Access-Control-Allow-Origin"), "only the API is shared, not %s", path)
	}
	plainOptions := request(http.MethodOptions, "/api/v1/instance", map[string]string{"Origin": "app://nexus-chat"})
	assert.Equal(t, http.StatusTeapot, plainOptions.Code, "not a preflight")
}

func TestTheWebClientServesEverythingElse(t *testing.T) {
	web := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) { _, _ = writer.Write([]byte("app")) })
	handler := NewHandler(Features{}, Options{Logger: slog.New(slog.DiscardHandler), WebClient: web})
	recorder := httptest.NewRecorder()

	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/login", nil))

	assert.Equal(t, "app", recorder.Body.String())
}

func TestLiveKitIsReachedNextToTheWebClient(t *testing.T) {
	answer := func(body string) http.Handler {
		return http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) { _, _ = writer.Write([]byte(body)) })
	}
	handler := NewHandler(Features{}, Options{
		Logger: slog.New(slog.DiscardHandler), WebClient: answer("app"), LiveKit: answer("livekit"),
	})
	get := func(path string) string {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		return recorder.Body.String()
	}

	assert.Equal(t, "livekit", get("/livekit/rtc"))
	assert.Equal(t, "app", get("/login"))
}

func TestNothingButTheWebClientCanRunAsAPage(t *testing.T) {
	const pages = "default-src 'self'"
	web := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Security-Policy", pages)
	})
	markup := http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		writer.Header().Set("Content-Type", "text/html")
		_, _ = writer.Write([]byte("<script>1</script>"))
	})
	handler := NewHandler(Features{}, Options{
		Logger: slog.New(slog.DiscardHandler), WebClient: web, LiveKit: markup, FederatedProxy: markup,
		Federation: func(http.Handler) http.Handler { return markup },
	})
	policy := func(path string) []string {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		return recorder.Header().Values("Content-Security-Policy")
	}

	assert.Equal(t, []string{pages}, policy("/login"), "the web client's own policy, and no second one")
	for _, path := range []string{"/api/v1/users/me", "/livekit/rtc", "/federated/other.example/x", "/federation/v1/x", "/healthz"} {
		assert.Equal(t, []string{"default-src 'none'; frame-ancestors 'none'; sandbox"}, policy(path), path)
	}
}

func TestOnlyTheAPIMayBeEmbeddedByOtherOrigins(t *testing.T) {
	handler := securityHeaders(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	policy := func(path string) string {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
		return recorder.Header().Get("Cross-Origin-Resource-Policy")
	}

	assert.Equal(t, "cross-origin", policy("/api/v1/users/0195/avatar"), "the desktop app shows avatars")
	assert.Equal(t, "cross-origin", policy("/federated/other.example/api/v1/users/0195/avatar"))
	assert.Equal(t, "same-origin", policy("/federated/other.example/livekit/rtc/validate"))
	assert.Equal(t, "same-origin", policy("/_expo/static/js/web/entry.js"))
	assert.Equal(t, "same-origin", policy("/login"))
}
