package voice

import (
	"net/http"
	"net/http/httputil"
	"net/url"
	"strings"
)

// LiveKitPath is where apps reach LiveKit through the instance, so a
// self-hoster publishes one HTTPS port for signalling (spec §4.9). Media
// still goes to LiveKit's own UDP ports.
const LiveKitPath = "/livekit"

// LiveKitProxy forwards /livekit/... to LiveKit's signalling server,
// WebSocket upgrades included.
func LiveKitProxy(target *url.URL) http.Handler {
	proxy := &httputil.ReverseProxy{
		Rewrite: func(request *httputil.ProxyRequest) {
			request.SetURL(target)
			request.Out.URL.Path = strings.TrimPrefix(request.In.URL.Path, LiveKitPath)
			request.Out.URL.RawPath = ""
			if request.Out.URL.Path == "" {
				request.Out.URL.Path = "/"
			}
			request.Out.Host = target.Host
		},
	}
	return proxy
}
