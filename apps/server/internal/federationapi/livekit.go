package federationapi

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
	"time"

	"github.com/aazam476/nexus-chat/apps/server/internal/federation"
)

// liveKitPrefix is where an instance's LiveKit signalling is, under
// /federated/{domain}: only its rtc endpoints, which is all apps use.
const liveKitPrefix = "/livekit/rtc"

// validatePath ends the address where LiveKit says why it refused a token.
const validatePath = "/validate"

const (
	// maximumValidation is how much of a validation answer is passed on;
	// LiveKit's are one line.
	maximumValidation = 4 << 10
	validationTimeout = 15 * time.Second
)

// foreignContentPolicy goes on everything another instance answers: were it
// ever opened as a page, it could neither run nor load anything here.
const foreignContentPolicy = "default-src 'none'; sandbox"

// errNoSocket means the other instance did not open the WebSocket.
var errNoSocket = errors.New("the other instance did not open a WebSocket")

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

// relayLiveKit forwards a device's LiveKit signalling to /livekit on
// domain, for calls in servers there: the WebSocket, and the request that
// asks why LiveKit refused one. The web app may only connect to its own
// instance (its Content-Security-Policy), and browsers cannot send a
// session token with a WebSocket, so the relay needs none: the LiveKit
// token in the query is what authenticates, at the other instance's
// LiveKit. It reaches only instances this one may federate with, and sends
// no credentials of this instance's. Media still goes straight to the
// other instance's LiveKit.
//
// Needing no session, the relay can also be opened as a link. What the
// other instance answers must therefore never become a page here, where it
// could read the web app's storage: nothing but a WebSocket's frames and a
// line of plain text passes.
func (proxy *Proxy) relayLiveKit(writer http.ResponseWriter, request *http.Request, domain, path string) {
	media := proxy.dependencies.Media
	socket := strings.EqualFold(request.Header.Get("Upgrade"), "websocket")
	// An escaped path (RawPath set) could mean something else at the other end.
	if media == nil || request.Method != http.MethodGet || request.URL.RawPath != "" || !socket && !strings.HasSuffix(path, validatePath) {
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
	target := &url.URL{Scheme: "https", Host: domain, Path: path, RawQuery: request.URL.RawQuery}
	if socket {
		relaySocket(writer, request, media.Transport(), target)
		return
	}
	relayValidation(writer, request, media.Transport(), target)
}

// relaySocket connects a device's WebSocket to target.
func relaySocket(writer http.ResponseWriter, request *http.Request, transport http.RoundTripper, target *url.URL) {
	relay := &httputil.ReverseProxy{
		Transport: transport,
		Rewrite: func(out *httputil.ProxyRequest) {
			out.Out.URL = target
			out.Out.Host = target.Host
			out.Out.Header.Del("Authorization")
			out.Out.Header.Del("Cookie")
		},
		ModifyResponse: func(response *http.Response) error {
			if response.StatusCode != http.StatusSwitchingProtocols {
				return errNoSocket
			}
			response.Header = handshakeHeaders(response.Header)
			return nil
		},
		ErrorHandler: func(writer http.ResponseWriter, _ *http.Request, _ error) { unreachableMedia(writer) },
	}
	relay.ServeHTTP(writer, request)
}

// handshakeHeaders keeps the headers that open a WebSocket. Any other,
// such as Set-Cookie, would speak for this instance.
func handshakeHeaders(answered http.Header) http.Header {
	kept := http.Header{}
	for _, name := range []string{
		"Connection", "Upgrade", "Sec-Websocket-Accept", "Sec-Websocket-Extensions", "Sec-Websocket-Protocol",
	} {
		if values := answered.Values(name); len(values) > 0 {
			kept[name] = values
		}
	}
	return kept
}

// relayValidation asks target why it refused a token, and passes on its
// status and its line of text as plain text.
func relayValidation(writer http.ResponseWriter, request *http.Request, transport http.RoundTripper, target *url.URL) {
	ctx, cancel := context.WithTimeout(request.Context(), validationTimeout)
	defer cancel()
	out, err := http.NewRequestWithContext(ctx, http.MethodGet, target.String(), nil)
	if err != nil {
		unreachableMedia(writer)
		return
	}
	response, err := transport.RoundTrip(out)
	if err != nil {
		unreachableMedia(writer)
		return
	}
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(io.LimitReader(response.Body, maximumValidation))
	if err != nil || response.StatusCode < http.StatusOK || response.StatusCode/100 == 3 {
		unreachableMedia(writer)
		return
	}
	headers := writer.Header()
	headers.Set("Content-Type", "text/plain; charset=utf-8")
	headers.Set("X-Content-Type-Options", "nosniff")
	headers.Set("Content-Security-Policy", foreignContentPolicy)
	headers.Set("Content-Disposition", "attachment")
	headers.Set("Cache-Control", "no-store")
	// For the desktop app, whose pages have an origin of their own. The
	// answer depends on nothing but the address asked for.
	headers.Set("Access-Control-Allow-Origin", "*")
	writer.WriteHeader(response.StatusCode)
	// The status line is sent; a broken copy cannot be reported.
	_, _ = writer.Write(body)
}

// unreachableMedia answers when the other instance's LiveKit did not.
func unreachableMedia(writer http.ResponseWriter) {
	writeError(writer, http.StatusBadGateway, "federation_unreachable", "That instance could not be reached.")
}
