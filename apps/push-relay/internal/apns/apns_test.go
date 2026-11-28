package apns

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aazam476/nexus-chat/apps/push-relay/internal/delivery"
)

var start = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

type movingClock struct{ now time.Time }

func (moving *movingClock) Now() time.Time { return moving.now }

func encodeKey(t *testing.T, key any) []byte {
	t.Helper()
	encoded, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	return pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: encoded})
}

type received struct {
	header http.Header
	path   string
	body   map[string]any
}

func newSender(t *testing.T, status int, reply string) (*Sender, *ecdsa.PrivateKey, *movingClock, *[]received) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	var requests []received
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		var body map[string]any
		raw, _ := io.ReadAll(request.Body)
		assert.NoError(t, json.Unmarshal(raw, &body))
		requests = append(requests, received{header: request.Header.Clone(), path: request.URL.Path, body: body})
		writer.WriteHeader(status)
		_, _ = writer.Write([]byte(reply))
	}))
	t.Cleanup(server.Close)
	clock := &movingClock{now: start}
	sender, err := New(Config{KeyPEM: encodeKey(t, key), KeyID: "KEY123", TeamID: "TEAM123", BaseURL: server.URL}, server.Client(), clock)
	require.NoError(t, err)
	return sender, key, clock, &requests
}

func TestSendsAnAlertTheExtensionCanReplace(t *testing.T) {
	sender, key, _, requests := newSender(t, http.StatusOK, "")

	err := sender.Send(context.Background(), delivery.Message{
		Token: "abc123", AppID: "chat.nexus.app", High: true, CollapseID: "c_1",
		Expiration: start.Add(time.Hour), Payload: []byte{1, 2, 3},
	})

	require.NoError(t, err)
	require.Len(t, *requests, 1)
	request := (*requests)[0]
	assert.Equal(t, "/3/device/abc123", request.path)
	assert.Equal(t, "chat.nexus.app", request.header.Get("apns-topic"))
	assert.Equal(t, "alert", request.header.Get("apns-push-type"))
	assert.Equal(t, "10", request.header.Get("apns-priority"))
	assert.Equal(t, strconv.FormatInt(start.Add(time.Hour).Unix(), 10), request.header.Get("apns-expiration"))
	assert.Equal(t, "c_1", request.header.Get("apns-collapse-id"))
	assert.Equal(t, map[string]any{
		"aps": map[string]any{"alert": map[string]any{"title": "New message"}, "mutable-content": 1.0, "sound": "default"},
		"p":   "AQID",
	}, request.body)

	token, err := jwt.Parse(strings.TrimPrefix(request.header.Get("Authorization"), "bearer "),
		func(*jwt.Token) (any, error) { return &key.PublicKey, nil },
		jwt.WithValidMethods([]string{"ES256"}), jwt.WithoutClaimsValidation())
	require.NoError(t, err)
	assert.Equal(t, "KEY123", token.Header["kid"])
	assert.Equal(t, "TEAM123", token.Claims.(jwt.MapClaims)["iss"])
}

func TestSendsSilentUpdatesInTheBackground(t *testing.T) {
	sender, _, _, requests := newSender(t, http.StatusOK, "")

	require.NoError(t, sender.Send(context.Background(), delivery.Message{Token: "abc", AppID: "chat.nexus.app", Payload: []byte{1}}))

	request := (*requests)[0]
	assert.Equal(t, "background", request.header.Get("apns-push-type"))
	assert.Equal(t, "5", request.header.Get("apns-priority"))
	assert.Empty(t, request.header.Get("apns-collapse-id"))
	assert.Equal(t, map[string]any{"content-available": 1.0}, request.body["aps"])
}

func TestTheProviderTokenIsReusedThenRenewed(t *testing.T) {
	sender, _, clock, requests := newSender(t, http.StatusOK, "")
	send := func() string {
		require.NoError(t, sender.Send(context.Background(), delivery.Message{Token: "abc", AppID: "a"}))
		return (*requests)[len(*requests)-1].header.Get("Authorization")
	}

	first := send()
	clock.now = start.Add(39 * time.Minute)
	assert.Equal(t, first, send())
	clock.now = start.Add(41 * time.Minute)
	assert.NotEqual(t, first, send())
}

func TestRejectedTokensAreReported(t *testing.T) {
	tests := map[string]struct {
		status int
		reply  string
		want   error
	}{
		"unregistered":   {http.StatusGone, `{"reason":"Unregistered"}`, delivery.ErrTokenRejected},
		"bad token":      {http.StatusBadRequest, `{"reason":"BadDeviceToken"}`, delivery.ErrTokenRejected},
		"other app":      {http.StatusBadRequest, `{"reason":"DeviceTokenNotForTopic"}`, delivery.ErrTokenRejected},
		"too many":       {http.StatusTooManyRequests, `{"reason":"TooManyRequests"}`, nil},
		"server trouble": {http.StatusServiceUnavailable, `not json`, nil},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			sender, _, _, _ := newSender(t, test.status, test.reply)

			err := sender.Send(context.Background(), delivery.Message{Token: "abc", AppID: "a"})

			require.Error(t, err)
			if test.want != nil {
				assert.ErrorIs(t, err, test.want)
			} else {
				require.NotErrorIs(t, err, delivery.ErrTokenRejected)
				assert.ErrorContains(t, err, "APNs returned HTTP")
			}
		})
	}
}

func TestSendReportsConnectionFailures(t *testing.T) {
	sender, _, _, _ := newSender(t, http.StatusOK, "")
	sender.baseURL = "http://127.0.0.1:1"
	require.ErrorContains(t, sender.Send(context.Background(), delivery.Message{Token: "abc"}), "calling APNs")
	sender.baseURL = "::not a url"
	assert.ErrorContains(t, sender.Send(context.Background(), delivery.Message{Token: "abc"}), "building APNs request")
}

func TestNewChecksTheKey(t *testing.T) {
	_, edwards, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)
	ecdsaKey, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	require.NoError(t, err)
	tests := map[string]struct {
		config  Config
		message string
	}{
		"not PEM":     {Config{KeyPEM: []byte("x"), KeyID: "k", TeamID: "t"}, "not a PEM file"},
		"not PKCS #8": {Config{KeyPEM: pem.EncodeToMemory(&pem.Block{Type: "X", Bytes: []byte{1}}), KeyID: "k", TeamID: "t"}, "reading the APNs key"},
		"wrong kind":  {Config{KeyPEM: encodeKey(t, edwards), KeyID: "k", TeamID: "t"}, "must be a P-256 key"},
		"missing ids": {Config{KeyPEM: encodeKey(t, ecdsaKey)}, "key ID and team ID are required"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := New(test.config, http.DefaultClient, &movingClock{now: start})
			assert.ErrorContains(t, err, test.message)
		})
	}
}
