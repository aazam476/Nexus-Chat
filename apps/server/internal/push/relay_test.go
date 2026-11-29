package push

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aazam476/nexus-chat/libs/httpsignature"
)

// fakeRelayServer checks every request's signature like the real relay.
func fakeRelayServer(t *testing.T, public ed25519.PublicKey, routes map[string]http.HandlerFunc) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		keyID, err := httpsignature.Verify(request, func(keyID string) (ed25519.PublicKey, error) {
			if keyID != KeyID(public) {
				return nil, httpsignature.ErrUnknownKey
			}
			return public, nil
		})
		if err != nil || keyID != KeyID(public) {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		route, found := routes[request.Method+" "+request.URL.Path]
		if !found {
			http.NotFound(writer, request)
			return
		}
		route(writer, request)
	}))
	t.Cleanup(server.Close)
	return server
}

func newKey(t *testing.T) (ed25519.PublicKey, ed25519.PrivateKey) {
	t.Helper()
	public, private, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)
	return public, private
}

func TestRegistrationCarriesAProofTheRelayCanCheck(t *testing.T) {
	public, private := newKey(t)
	var body map[string]any
	server := fakeRelayServer(t, public, map[string]http.HandlerFunc{
		"POST /v1/instances": func(writer http.ResponseWriter, request *http.Request) {
			assert.NoError(t, json.NewDecoder(request.Body).Decode(&body))
			_, _ = writer.Write([]byte(`{"instance_id":"x","domain":"home.example"}`))
		},
	})

	require.NoError(t, NewRelayClient(server.URL, private, server.Client()).Register(context.Background(), "home.example", now))

	assert.Equal(t, "home.example", body["domain"])
	assert.Equal(t, KeyID(public), body["public_key"])
	proof, err := base64.RawURLEncoding.DecodeString(body["proof"].(string))
	require.NoError(t, err)
	assert.True(t, ed25519.Verify(public, RegistrationMessage("home.example", public, now.Unix()), proof))
}

func TestRegistrationMessageMatchesTheRelay(t *testing.T) {
	key := make([]byte, 32)
	key[0] = 0xff
	// The same example as the relay's instances.TestRegistrationMessageIsFixed.
	assert.Equal(t, "nexus-chat-relay-register\nhome.example\n_wAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA\n1798459200",
		string(RegistrationMessage("home.example", key, 1798459200)))
}

func TestSendAndDeleteTalkToTheRelay(t *testing.T) {
	public, private := newKey(t)
	server := fakeRelayServer(t, public, map[string]http.HandlerFunc{
		"POST /v1/push": func(writer http.ResponseWriter, _ *http.Request) {
			_, _ = writer.Write([]byte(`{"results":[{"accepted":true},{"accepted":false,"error":"handle_unknown"}]}`))
		},
		"DELETE /v1/handles/h_known": func(writer http.ResponseWriter, _ *http.Request) { writer.WriteHeader(http.StatusNoContent) },
		"DELETE /v1/handles/h_broken": func(writer http.ResponseWriter, _ *http.Request) {
			writer.WriteHeader(http.StatusInternalServerError)
		},
	})
	relay := NewRelayClient(server.URL, private, server.Client())

	results, err := relay.Send(context.Background(), []relayPush{{Handle: "h_a"}, {Handle: "h_b"}})
	require.NoError(t, err)
	assert.Equal(t, []relayResult{{Accepted: true}, {Error: "handle_unknown"}}, results)
	_, err = relay.Send(context.Background(), []relayPush{{Handle: "h_a"}})
	require.ErrorContains(t, err, "different number of pushes")

	require.NoError(t, relay.DeleteHandle(context.Background(), "h_known"))
	require.NoError(t, relay.DeleteHandle(context.Background(), "h_unknown"), "a handle the relay does not know is already gone")
	var refused *RefusedError
	require.ErrorAs(t, relay.DeleteHandle(context.Background(), "h_broken"), &refused)
	assert.Equal(t, "http_500", refused.Code)
}

func TestRefusalsAreReadAndFailuresReported(t *testing.T) {
	public, private := newKey(t)
	server := fakeRelayServer(t, public, map[string]http.HandlerFunc{
		"POST /v1/instances": func(writer http.ResponseWriter, _ *http.Request) {
			writer.WriteHeader(http.StatusForbidden)
			_, _ = writer.Write([]byte(`{"error":"instance_blocked","message":"blocked","reason":"spam"}`))
		},
		"POST /v1/push": func(writer http.ResponseWriter, _ *http.Request) { _, _ = writer.Write([]byte(`not json`)) },
	})
	relay := NewRelayClient(server.URL, private, server.Client())

	err := relay.Register(context.Background(), "home.example", now)
	var refused *RefusedError
	require.ErrorAs(t, err, &refused)
	assert.Equal(t, RefusedError{Status: 403, Code: "instance_blocked", Message: "blocked", Reason: "spam"}, *refused)
	assert.Contains(t, err.Error(), "403 instance_blocked")
	_, err = relay.Send(context.Background(), []relayPush{{Handle: "h_a"}})
	require.ErrorContains(t, err, "reading the push relay's answer")

	_, otherPrivate := newKey(t)
	err = NewRelayClient(server.URL, otherPrivate, server.Client()).Register(context.Background(), "home.example", now)
	require.ErrorAs(t, err, &refused)
	assert.Equal(t, http.StatusUnauthorized, refused.Status, "a request signed by another key is refused")

	require.ErrorContains(t, NewRelayClient("http://127.0.0.1:1", private, http.DefaultClient).DeleteHandle(context.Background(), "h"), "calling the push relay")
	require.ErrorContains(t, NewRelayClient("::bad", private, http.DefaultClient).DeleteHandle(context.Background(), "h"), "building relay request")
}
