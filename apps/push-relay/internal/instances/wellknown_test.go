package instances

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func wellKnownServer(t *testing.T, handler http.HandlerFunc) (*WellKnown, string) {
	t.Helper()
	server := httptest.NewTLSServer(handler)
	t.Cleanup(server.Close)
	return NewWellKnownWithClient(server.Client()), strings.TrimPrefix(server.URL, "https://")
}

func TestWellKnownReadsThePushKey(t *testing.T) {
	key := newSigner(t).public
	fetcher, domain := wellKnownServer(t, func(writer http.ResponseWriter, request *http.Request) {
		assert.Equal(t, "/.well-known/nexus-chat", request.URL.Path)
		_, _ = writer.Write([]byte(`{"domain":"x","push_key":"` + base64.RawURLEncoding.EncodeToString(key) + `"}`))
	})

	published, err := fetcher.PushKey(context.Background(), domain)

	require.NoError(t, err)
	assert.Equal(t, []byte(key), published)
}

func TestWellKnownRefusesBadDocuments(t *testing.T) {
	tests := map[string]http.HandlerFunc{
		"not found": func(writer http.ResponseWriter, _ *http.Request) { writer.WriteHeader(http.StatusNotFound) },
		"redirect": func(writer http.ResponseWriter, request *http.Request) {
			http.Redirect(writer, request, "https://elsewhere.example/", http.StatusFound)
		},
		"not JSON":    func(writer http.ResponseWriter, _ *http.Request) { _, _ = writer.Write([]byte("<html>")) },
		"no push key": func(writer http.ResponseWriter, _ *http.Request) { _, _ = writer.Write([]byte(`{}`)) },
		"bad base64":  func(writer http.ResponseWriter, _ *http.Request) { _, _ = writer.Write([]byte(`{"push_key":"!!"}`)) },
	}
	for name, handler := range tests {
		t.Run(name, func(t *testing.T) {
			fetcher, domain := wellKnownServer(t, handler)

			_, err := fetcher.PushKey(context.Background(), domain)

			assert.Error(t, err)
		})
	}
	fetcher, _ := wellKnownServer(t, nil)
	_, err := fetcher.PushKey(context.Background(), "bad host name")
	assert.ErrorContains(t, err, "building well-known request")
}

func TestTheRealFetcherRefusesPrivateAddresses(t *testing.T) {
	fetcher, domain := wellKnownServer(t, func(writer http.ResponseWriter, _ *http.Request) {
		_, _ = writer.Write([]byte(`{"push_key":"AA"}`))
	})
	_, err := NewWellKnown().PushKey(context.Background(), domain)
	require.ErrorIs(t, err, errPrivateAddress, "the test server listens on loopback")
	_, err = fetcher.PushKey(context.Background(), domain)
	assert.NoError(t, err, "the same server is reachable without the guard")
}

func TestPublicAddress(t *testing.T) {
	public := []string{"93.184.215.14", "2606:2800:21f:cb07:6820:80da:af6b:8b2c", "::ffff:93.184.215.14"}
	private := []string{
		"127.0.0.1", "10.1.2.3", "172.16.0.1", "192.168.1.1", "169.254.169.254", "100.64.0.1",
		"0.0.0.0", "::1", "fe80::1", "fc00::1", "224.0.0.1", "::ffff:10.0.0.1",
	}
	for _, address := range public {
		assert.True(t, publicAddress(netip.MustParseAddr(address)), address)
	}
	for _, address := range private {
		assert.False(t, publicAddress(netip.MustParseAddr(address)), address)
	}
	assert.Error(t, refusePrivate("tcp", "not an address", nil))
}
