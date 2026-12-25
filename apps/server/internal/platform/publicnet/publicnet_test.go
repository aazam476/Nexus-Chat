package publicnet

import (
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestOnlyAddressesOnThePublicInternetArePublic(t *testing.T) {
	for _, address := range []string{
		"93.184.215.14", "1.1.1.1", "2606:2800:220:1::1", "::ffff:93.184.215.14",
		"64:ff9b::5db8:d70e", // 93.184.215.14 through NAT64
	} {
		assert.True(t, Public(netip.MustParseAddr(address)), address)
	}
	for _, address := range []string{
		"127.0.0.1", "10.1.2.3", "172.16.0.1", "192.168.1.1", "169.254.169.254", "100.64.0.1",
		"0.0.0.0", "0.1.2.3", "192.0.0.192", "198.18.0.1", "224.0.0.1", "240.0.0.1", "255.255.255.255",
		"::", "::1", "::7f00:1", "fc00::1", "fe80::1", "fec0::1", "ff02::1", "::ffff:127.0.0.1", "::ffff:10.0.0.1",
		"64:ff9b::a9fe:a9fe", // 169.254.169.254 through NAT64
		"64:ff9b:1::a00:1", "2001:0:4136:e378:8000:63bf:3fff:fdd2", "2002:7f00:1::1",
	} {
		assert.False(t, Public(netip.MustParseAddr(address)), address)
	}
}

func TestTheDialerChecksEveryAddressItConnectsTo(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0") //nolint:noctx // a test listener
	require.NoError(t, err)
	defer func() { _ = listener.Close() }()

	_, err = Dialer(time.Second, nil).DialContext(t.Context(), "tcp", listener.Addr().String())
	require.ErrorIs(t, err, ErrNotPublic)
	connection, err := Dialer(time.Second, netip.Addr.IsLoopback).DialContext(t.Context(), "tcp", listener.Addr().String())
	require.NoError(t, err)
	require.NoError(t, connection.Close())

	control := Dialer(time.Second, nil).Control
	require.NoError(t, control("tcp", "93.184.215.14:443", nil))
	require.NoError(t, control("tcp6", "[2606:2800:220:1::1]:443", nil))
	require.ErrorIs(t, control("tcp6", "[fe80::1%eth0]:443", nil), ErrNotPublic)
	require.Error(t, control("tcp", "not an address", nil))
}
