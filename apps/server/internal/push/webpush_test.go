package push

import (
	"context"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func pushService(t *testing.T, status int, seen *http.Header) *httptest.Server {
	t.Helper()
	server := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		*seen = request.Header.Clone()
		writer.WriteHeader(status)
	}))
	t.Cleanup(server.Close)
	return server
}

func browserSubscription(t *testing.T, endpoint string) subscription {
	t.Helper()
	key, err := ecdh.P256().GenerateKey(rand.Reader)
	require.NoError(t, err)
	auth := make([]byte, authLength)
	_, _ = rand.Read(auth)
	return subscription{Endpoint: endpoint, P256dh: key.PublicKey().Bytes(), Auth: auth}
}

func newSender(t *testing.T, client *http.Client) *WebPushSender {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	sender, err := NewWebPushSender(key, client)
	require.NoError(t, err)
	return sender
}

func TestWebPushIsEncryptedAndSignedWithTheVAPIDKey(t *testing.T) {
	var seen http.Header
	server := pushService(t, http.StatusCreated, &seen)
	sender := newSender(t, server.Client())

	err := sender.Send(context.Background(), webPushMessage{
		subscription: browserSubscription(t, server.URL+"/sub"), payload: []byte{1, 1, 2},
		high: true, ttlSeconds: 60, subject: "https://home.example",
	})

	require.NoError(t, err)
	assert.Equal(t, "aes128gcm", seen.Get("Content-Encoding"), "RFC 8291 encryption")
	assert.Equal(t, "60", seen.Get("TTL"))
	assert.Equal(t, "high", seen.Get("Urgency"))
	assert.True(t, strings.HasPrefix(seen.Get("Authorization"), "vapid t="), seen.Get("Authorization"))
	assert.Contains(t, seen.Get("Authorization"), "k="+sender.PublicKey())
	assert.Len(t, sender.PublicKey(), 87, "an uncompressed P-256 point in unpadded base64url")
}

func TestWebPushAnswersAreRead(t *testing.T) {
	for status, want := range map[int]error{http.StatusGone: errSubscriptionGone, http.StatusNotFound: errSubscriptionGone} {
		var seen http.Header
		server := pushService(t, status, &seen)
		err := newSender(t, server.Client()).Send(context.Background(), webPushMessage{subscription: browserSubscription(t, server.URL)})
		require.ErrorIs(t, err, want)
	}
	var seen http.Header
	server := pushService(t, http.StatusInternalServerError, &seen)
	err := newSender(t, server.Client()).Send(context.Background(), webPushMessage{subscription: browserSubscription(t, server.URL)})
	require.ErrorContains(t, err, "HTTP 500")
	assert.Equal(t, "normal", seen.Get("Urgency"))

	err = newSender(t, server.Client()).Send(context.Background(), webPushMessage{subscription: subscription{Endpoint: server.URL}})
	require.ErrorContains(t, err, "sending Web Push", "keys that are not a subscription's")
}

func TestThePublicClientRefusesPrivateAddresses(t *testing.T) {
	var seen http.Header
	server := pushService(t, http.StatusCreated, &seen)
	sender := newSender(t, PublicClient())

	err := sender.Send(context.Background(), webPushMessage{subscription: browserSubscription(t, server.URL)})

	require.ErrorIs(t, err, errPrivateAddress, "the test server listens on loopback")
	require.Error(t, refusePrivate("tcp", "not an address", nil))
	for _, address := range []string{"127.0.0.1", "10.0.0.1", "192.168.1.1", "169.254.169.254", "100.64.0.1", "::1", "fc00::1", "::ffff:10.0.0.1"} {
		assert.False(t, publicAddress(netip.MustParseAddr(address)), address)
	}
	assert.True(t, publicAddress(netip.MustParseAddr("93.184.215.14")))
}
