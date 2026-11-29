package push

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"syscall"
	"time"
)

// webPushTimeout bounds one request to a push service.
const webPushTimeout = 15 * time.Second

// errPrivateAddress stops a Web Push endpoint, which any user may choose,
// from making the instance reach its own network.
var errPrivateAddress = errors.New("the push endpoint resolves to a private or local address")

// PublicClient returns an HTTP client for Web Push endpoints. It connects
// only to public addresses (checked after DNS resolution) and follows no
// redirects.
func PublicClient() *http.Client {
	dialer := &net.Dialer{Timeout: webPushTimeout, Control: refusePrivate}
	return &http.Client{
		Timeout:       webPushTimeout,
		Transport:     &http.Transport{DialContext: dialer.DialContext, TLSHandshakeTimeout: webPushTimeout, ForceAttemptHTTP2: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
}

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

// publicAddress reports whether ip is reachable on the public internet,
// refusing carrier-grade NAT space (RFC 6598) too.
func publicAddress(ip netip.Addr) bool {
	ip = ip.Unmap()
	sharedAddressSpace := netip.PrefixFrom(netip.AddrFrom4([4]byte{100, 64, 0, 0}), 10)
	return ip.IsGlobalUnicast() && !ip.IsPrivate() && !sharedAddressSpace.Contains(ip)
}
