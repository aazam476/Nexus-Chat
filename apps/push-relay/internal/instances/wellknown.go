package instances

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

// wellKnownLimit caps how much of a /.well-known/nexus-chat response is
// read. The document is a few hundred bytes.
const wellKnownLimit = 64 << 10

// fetchTimeout bounds the whole well-known request.
const fetchTimeout = 10 * time.Second

// errPrivateAddress stops the relay from being used to reach its own
// network: a registration names any domain, and that domain could resolve
// to an internal address.
var errPrivateAddress = errors.New("the domain resolves to a private or local address")

// WellKnown reads push keys from https://{domain}/.well-known/nexus-chat.
type WellKnown struct {
	client *http.Client
}

// NewWellKnown returns a WellKnown that refuses private, loopback and
// link-local addresses and never follows redirects.
func NewWellKnown() *WellKnown {
	dialer := &net.Dialer{Timeout: fetchTimeout, Control: refusePrivate}
	transport := &http.Transport{
		DialContext:         dialer.DialContext,
		TLSHandshakeTimeout: fetchTimeout,
		ForceAttemptHTTP2:   true,
	}
	return NewWellKnownWithClient(&http.Client{Transport: transport})
}

// NewWellKnownWithClient returns a WellKnown using client. Tests pass a
// client that trusts their test server; production uses [NewWellKnown].
func NewWellKnownWithClient(client *http.Client) *WellKnown {
	copied := *client
	copied.Timeout = fetchTimeout
	copied.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &WellKnown{client: &copied}
}

// PushKey returns the push_key the domain publishes.
func (wellKnown *WellKnown) PushKey(ctx context.Context, domain string) ([]byte, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://"+domain+"/.well-known/nexus-chat", nil)
	if err != nil {
		return nil, fmt.Errorf("building well-known request: %w", err)
	}
	response, err := wellKnown.client.Do(request)
	if err != nil {
		return nil, fmt.Errorf("fetching well-known document: %w", err)
	}
	defer func() { _ = response.Body.Close() }() // read-only; nothing to report
	if response.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("well-known document returned HTTP %d", response.StatusCode)
	}
	var document struct {
		PushKey string `json:"push_key"`
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, wellKnownLimit)).Decode(&document); err != nil {
		return nil, fmt.Errorf("reading well-known document: %w", err)
	}
	key, err := base64.RawURLEncoding.DecodeString(document.PushKey)
	if err != nil || len(key) == 0 {
		return nil, errors.New("well-known document has no valid push_key")
	}
	return key, nil
}

// refusePrivate runs after DNS resolution, so it sees the real address the
// connection goes to (a name cannot pass the check and then resolve
// elsewhere).
func refusePrivate(_ string, address string, _ syscall.RawConn) error {
	addressPort, err := netip.ParseAddrPort(address)
	if err != nil {
		return fmt.Errorf("parsing dial address: %w", err)
	}
	if !publicAddress(addressPort.Addr()) {
		return errPrivateAddress
	}
	return nil
}

// publicAddress reports whether ip is reachable on the public internet.
// Carrier-grade NAT space (RFC 6598) is refused too; netip.IsPrivate does
// not cover it.
func publicAddress(ip netip.Addr) bool {
	ip = ip.Unmap()
	sharedAddressSpace := netip.PrefixFrom(netip.AddrFrom4([4]byte{100, 64, 0, 0}), 10)
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !sharedAddressSpace.Contains(ip)
}
