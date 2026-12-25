package federation

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"time"

	"github.com/aazam476/nexus-chat/apps/server/internal/platform/publicnet"
)

const (
	// connectTimeout is for reaching a peer, and again for its TLS handshake.
	connectTimeout = 10 * time.Second
	// answerTimeout is how long a peer may think about a request it has in full.
	answerTimeout = 30 * time.Second
	// exchangeTimeout bounds a whole exchange, the answer's body included,
	// except a relayed one.
	exchangeTimeout = 15 * time.Second
	// stallTimeout is how long a relayed answer may stop arriving.
	stallTimeout = 30 * time.Second
	// maximumHeaders is how much of an answer's headers is read.
	maximumHeaders = 64 << 10
)

// errRedirect means a peer answered with a redirect. The protocol has none:
// an instance whose API is elsewhere says so in its discovery document.
var errRedirect = errors.New("the instance answered with a redirect")

// NetworkOptions say how other instances are reached.
type NetworkOptions struct {
	// Roots are the certificate authorities trusted; nil means the system's.
	Roots *x509.CertPool
	// AllowPrivate also connects to private and local addresses, for a
	// federation inside one network.
	AllowPrivate bool
}

// NewHTTPClient returns the client for requests to other instances.
//
// Any domain can say where its API is, and any user can have a request sent
// to it through the relay, which hands the answer back. So the client
// connects only to public addresses, unless AllowPrivate is set, and
// follows no redirects: otherwise a hostile domain could read this server's
// own network through it. For the same reason it uses no HTTP proxy, whose
// address would be checked in place of the peer's.
func NewHTTPClient(options NetworkOptions) *http.Client {
	dialer := publicnet.Dialer(connectTimeout, nil)
	if options.AllowPrivate {
		dialer = &net.Dialer{Timeout: connectTimeout}
	}
	return &http.Client{
		Transport: &http.Transport{
			DialContext:         dialer.DialContext,
			TLSClientConfig:     &tls.Config{RootCAs: options.Roots, MinVersion: tls.VersionTLS12},
			TLSHandshakeTimeout: connectTimeout, ResponseHeaderTimeout: answerTimeout, IdleConnTimeout: 90 * time.Second,
			MaxIdleConns: 100, ForceAttemptHTTP2: true, MaxResponseHeaderBytes: maximumHeaders,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

// exchange sends req and returns the answer, or ErrUnreachable.
func exchange(client *http.Client, req *http.Request) (*http.Response, error) {
	response, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	if response.StatusCode/100 == 3 {
		_ = response.Body.Close()
		return nil, fmt.Errorf("%w: %w", ErrUnreachable, errRedirect)
	}
	return response, nil
}

// answerBody is the body of a peer's answer. Closing it frees the request;
// with a stall limit, so does a peer that stops sending.
type answerBody struct {
	io.ReadCloser
	cancel context.CancelFunc
	stall  time.Duration
}

// Read reads the body, giving up after the stall limit when there is one.
func (body *answerBody) Read(buffer []byte) (int, error) {
	if body.stall > 0 {
		// Only waiting for the peer counts, not a device slow to take what came.
		timer := time.AfterFunc(body.stall, body.cancel)
		defer timer.Stop()
	}
	return body.ReadCloser.Read(buffer) //nolint:wrapcheck // a reader's errors, io.EOF above all, pass through as they are
}

// Close closes the body and ends the request.
func (body *answerBody) Close() error {
	defer body.cancel()
	return body.ReadCloser.Close() //nolint:wrapcheck // as the body reports it
}
