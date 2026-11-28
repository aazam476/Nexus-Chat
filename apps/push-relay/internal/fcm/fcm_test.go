package fcm

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aazam476/nexus-chat/apps/push-relay/internal/clock"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/delivery"
)

var start = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

type fakeGoogle struct {
	server      *httptest.Server
	tokenCalls  atomic.Int32
	status      int
	reply       string
	lastBody    map[string]any
	lastHeaders http.Header
}

func newFakeGoogle(t *testing.T) *fakeGoogle {
	t.Helper()
	google := &fakeGoogle{status: http.StatusOK, reply: `{"name":"projects/nexus/messages/1"}`}
	mux := http.NewServeMux()
	mux.HandleFunc("POST /token", func(writer http.ResponseWriter, request *http.Request) {
		google.tokenCalls.Add(1)
		assert.NoError(t, request.ParseForm())
		assert.Equal(t, "urn:ietf:params:oauth:grant-type:jwt-bearer", request.Form.Get("grant_type"))
		writer.Header().Set("Content-Type", "application/json")
		_, _ = writer.Write([]byte(`{"access_token":"access-1","token_type":"Bearer","expires_in":3600}`))
	})
	mux.HandleFunc("POST /v1/projects/nexus/messages:send", func(writer http.ResponseWriter, request *http.Request) {
		raw, _ := io.ReadAll(request.Body)
		google.lastBody = nil
		assert.NoError(t, json.Unmarshal(raw, &google.lastBody))
		google.lastHeaders = request.Header.Clone()
		writer.WriteHeader(google.status)
		_, _ = writer.Write([]byte(google.reply))
	})
	google.server = httptest.NewServer(mux)
	t.Cleanup(google.server.Close)
	return google
}

func account(t *testing.T, tokenURL string) []byte {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	require.NoError(t, err)
	encoded, err := x509.MarshalPKCS8PrivateKey(key)
	require.NoError(t, err)
	contents, err := json.Marshal(serviceAccount{
		ProjectID: "nexus", ClientEmail: "relay@nexus.iam.gserviceaccount.com",
		PrivateKey: string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: encoded})), TokenURI: tokenURL,
	})
	require.NoError(t, err)
	return contents
}

func newSender(t *testing.T, google *fakeGoogle) *Sender {
	t.Helper()
	sender, err := New(account(t, google.server.URL+"/token"), google.server.URL, google.server.Client(), clock.Fixed{Time: start})
	require.NoError(t, err)
	return sender
}

func TestSendsADataOnlyMessage(t *testing.T) {
	google := newFakeGoogle(t)
	sender := newSender(t, google)

	for range 2 {
		require.NoError(t, sender.Send(context.Background(), delivery.Message{
			Token: "fcm-token", AppID: "chat.nexus.app", High: true, CollapseID: "c_1",
			Expiration: start.Add(90 * time.Minute), Payload: []byte{1, 2, 3},
		}))
	}

	assert.Equal(t, int32(1), google.tokenCalls.Load(), "the access token is reused")
	assert.Equal(t, "Bearer access-1", google.lastHeaders.Get("Authorization"))
	assert.Equal(t, map[string]any{"message": map[string]any{
		"token": "fcm-token",
		"data":  map[string]any{"p": "AQID"},
		"android": map[string]any{
			"priority": "HIGH", "ttl": "5400s", "collapse_key": "c_1", "restricted_package_name": "chat.nexus.app",
		},
	}}, google.lastBody)
}

func TestNormalPriorityAndExpiredMessages(t *testing.T) {
	google := newFakeGoogle(t)
	sender := newSender(t, google)

	require.NoError(t, sender.Send(context.Background(), delivery.Message{Token: "t", AppID: "a", Expiration: start.Add(-time.Hour)}))

	android := google.lastBody["message"].(map[string]any)["android"].(map[string]any)
	assert.Equal(t, "NORMAL", android["priority"])
	assert.Equal(t, "0s", android["ttl"])
	assert.NotContains(t, android, "collapse_key")
}

func TestRejectedTokensAreReported(t *testing.T) {
	tests := map[string]struct {
		status   int
		reply    string
		rejected bool
	}{
		"not found":    {http.StatusNotFound, `{"error":{"status":"NOT_FOUND"}}`, true},
		"unregistered": {http.StatusBadRequest, `{"error":{"status":"INVALID_ARGUMENT","details":[{"errorCode":"UNREGISTERED"}]}}`, true},
		"quota":        {http.StatusTooManyRequests, `{"error":{"status":"RESOURCE_EXHAUSTED","details":[{"errorCode":"QUOTA_EXCEEDED"}]}}`, false},
		"not JSON":     {http.StatusBadGateway, `<html>`, false},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			google := newFakeGoogle(t)
			google.status, google.reply = test.status, test.reply
			err := newSender(t, google).Send(context.Background(), delivery.Message{Token: "t", AppID: "a"})

			require.Error(t, err)
			assert.Equal(t, test.rejected, errors.Is(err, delivery.ErrTokenRejected), err)
		})
	}
}

func TestSendReportsFailures(t *testing.T) {
	google := newFakeGoogle(t)
	sender := newSender(t, google)
	require.NoError(t, sender.Send(context.Background(), delivery.Message{Token: "t"}))

	sender.endpoint = "http://127.0.0.1:1/send"
	require.ErrorContains(t, sender.Send(context.Background(), delivery.Message{Token: "t"}), "calling FCM")
	sender.endpoint = "::bad"
	require.ErrorContains(t, sender.Send(context.Background(), delivery.Message{Token: "t"}), "building FCM request")

	broken, err := New(account(t, "http://127.0.0.1:1/token"), google.server.URL, google.server.Client(), clock.Fixed{Time: start})
	require.NoError(t, err)
	assert.ErrorContains(t, broken.Send(context.Background(), delivery.Message{Token: "t"}), "getting FCM access token")
}

func TestNewChecksTheServiceAccount(t *testing.T) {
	_, err := New([]byte("{"), "", http.DefaultClient, clock.Fixed{})
	require.ErrorContains(t, err, "reading the FCM service account")
	_, err = New([]byte(`{"project_id":"p"}`), "", http.DefaultClient, clock.Fixed{})
	require.ErrorContains(t, err, "needs project_id, client_email")
	assert.True(t, strings.HasPrefix(ProductionURL, "https://"))
}
