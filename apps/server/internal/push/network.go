package push

import (
	"net/http"
	"time"

	"github.com/aazam476/nexus-chat/apps/server/internal/platform/publicnet"
)

// webPushTimeout bounds one request to a push service.
const webPushTimeout = 15 * time.Second

// PublicClient returns an HTTP client for Web Push endpoints, which any
// user may choose. It connects only to public addresses, so that nobody
// can make the instance reach its own network, and follows no redirects.
func PublicClient() *http.Client {
	return &http.Client{
		Timeout: webPushTimeout,
		Transport: &http.Transport{
			DialContext:         publicnet.Dialer(webPushTimeout, nil).DialContext,
			TLSHandshakeTimeout: webPushTimeout, ForceAttemptHTTP2: true,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}
