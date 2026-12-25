// Package publicnet keeps connections to addresses that users or other
// instances choose away from this server's own network. Link previews, Web
// Push endpoints and federation all connect through it.
//
// Start reading at [Dialer].
package publicnet

import (
	"errors"
	"fmt"
	"net"
	"net/netip"
	"syscall"
	"time"
)

// ErrNotPublic means a connection would have left the public internet for
// a private, local or reserved address.
var ErrNotPublic = errors.New("the address is private, local or reserved")

// translated is NAT64's well-known prefix (RFC 6052). An address in it
// reaches the IPv4 address in its last four bytes.
var translated = netip.MustParsePrefix("64:ff9b::/96") //nolint:gochecknoglobals // a constant prefix

// reserved are the ranges off the public internet that netip has no
// predicate for.
var reserved = []netip.Prefix{ //nolint:gochecknoglobals // constant prefixes
	netip.MustParsePrefix("0.0.0.0/8"),      // this network (RFC 1122)
	netip.MustParsePrefix("100.64.0.0/10"),  // carrier and cloud networks (RFC 6598)
	netip.MustParsePrefix("192.0.0.0/24"),   // protocol assignments (RFC 6890)
	netip.MustParsePrefix("198.18.0.0/15"),  // network benchmarks (RFC 2544)
	netip.MustParsePrefix("240.0.0.0/4"),    // reserved (RFC 1112)
	netip.MustParsePrefix("::/96"),          // IPv4-compatible addresses (RFC 4291)
	netip.MustParsePrefix("64:ff9b:1::/48"), // NAT64 inside one network (RFC 8215)
	netip.MustParsePrefix("2001::/32"),      // Teredo, which holds an IPv4 address (RFC 4380)
	netip.MustParsePrefix("2002::/16"),      // 6to4, which holds an IPv4 address (RFC 3056)
	netip.MustParsePrefix("fec0::/10"),      // old site-local addresses (RFC 3879)
}

// Public reports whether address is on the public internet.
func Public(address netip.Addr) bool {
	address = address.Unmap()
	if translated.Contains(address) {
		bytes := address.As16()
		address = netip.AddrFrom4([4]byte(bytes[12:]))
	}
	if !address.IsGlobalUnicast() || address.IsPrivate() {
		return false
	}
	for _, prefix := range reserved {
		if prefix.Contains(address) {
			return false
		}
	}
	return true
}

// Dialer returns a dialer that connects only to addresses allow accepts;
// nil accepts [Public] ones. It checks the resolved address of every
// connection, so neither a DNS name nor a redirect can slip an internal
// address past it.
func Dialer(timeout time.Duration, allow func(netip.Addr) bool) *net.Dialer {
	if allow == nil {
		allow = Public
	}
	return &net.Dialer{
		Timeout: timeout,
		Control: func(_ string, address string, _ syscall.RawConn) error {
			parsed, err := netip.ParseAddrPort(address)
			if err != nil {
				return fmt.Errorf("checking the address %q: %w", address, err)
			}
			if !allow(parsed.Addr()) {
				return ErrNotPublic
			}
			return nil
		},
	}
}
