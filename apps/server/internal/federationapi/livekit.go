package federationapi

import (
	"context"
	"errors"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"

	"github.com/aazam476/nexus-chat/apps/server/internal/federation"
)

// liveKitPrefix is where an instance's LiveKit signalling is, under
// /federated/{domain}: only its rtc endpoints, which is all apps use.
const liveKitPrefix = "/livekit/rtc"

// MediaPeers is how LiveKit signalling reaches other instances;
// *federation.Client is one.
type MediaPeers interface {
	Check(ctx context.Context, domain string) error
	Transport() http.RoundTripper
}

// liveKitPath reports whether path is LiveKit signalling under /federated/{domain}.
func liveKitPath(path string) bool {
	return (path == liveKitPrefix || strings.HasPrefix(path, liveKitPrefix+"/")) &&
		!strings.Contains(path, "..") && !strings.Contains(path, "//") && !strings.Contains(path+"/", "/./") &&
		!strings.ContainsAny(path, "#\\%")
}

// relayLiveKit forwards a device's LiveKit signalling (WebSocket upgrades
// included) to /livekit on domain, for calls in servers there. The web app
// may only connect to its own instance (its Content-Security-Policy), and
// browsers cannot send a session token with a WebSocket, so the relay
// needs none: the LiveKit token in the query is what authenticates, at
// the other instance's LiveKit. It reaches only instances this one may
// federate with, and sends no credentials of this instance's. Media still
// goes straight to the other instance's LiveKit.
func (proxy *Proxy) relayLiveKit(writer http.ResponseWriter, request *http.Request, domain, path string) {
	media := proxy.dependencies.Media
	// An escaped path (RawPath set) could mean something else at the other end.
	if media == nil || request.Method != http.MethodGet || request.URL.RawPath != "" {
		writeError(writer, http.StatusNotFound, "not_found", "Use /federated/{domain}/api/v1/...")
		return
	}
	if err := media.Check(request.Context(), domain); err != nil {
		if errors.Is(err, federation.ErrDenied) {
			writeError(writer, http.StatusForbidden, "federation_denied", "This instance does not federate with that one.")
			return
		}
		writeError(writer, http.StatusServiceUnavailable, "federation_unavailable", "Federation is not set up on this instance.")
		return
	}
	relay := &httputil.ReverseProxy{
		Transport: media.Transport(),
		Rewrite: func(out *httputil.ProxyRequest) {
			out.Out.URL = &url.URL{Scheme: "https", Host: domain, Path: path, RawQuery: request.URL.RawQuery}
			out.Out.Host = domain
			out.Out.Header.Del("Authorization")
			out.Out.Header.Del("Cookie")
		},
		ErrorHandler: func(writer http.ResponseWriter, _ *http.Request, _ error) {
			writeError(writer, http.StatusBadGateway, "federation_unreachable", "That instance could not be reached.")
		},
	}
	relay.ServeHTTP(writer, request)
}
