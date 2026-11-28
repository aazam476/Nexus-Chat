package relayhttp

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	"github.com/aazam476/nexus-chat/apps/push-relay/internal/clock"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/delivery"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/handles"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/instances"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/relaydbtest"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/tokenbox"
	"github.com/aazam476/nexus-chat/libs/httpsignature"
)

// published is a fake well-known: domain → the push key it lists.
type published struct {
	mutex sync.Mutex
	keys  map[string][]byte
}

func (fake *published) PushKey(_ context.Context, domain string) ([]byte, error) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	return fake.keys[domain], nil
}

// phone records what reached APNs or FCM.
type phone struct {
	mutex    sync.Mutex
	messages []delivery.Message
}

func (fake *phone) Send(_ context.Context, message delivery.Message) error {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	fake.messages = append(fake.messages, message)
	return nil
}

func (fake *phone) received() []delivery.Message {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	return append([]delivery.Message(nil), fake.messages...)
}

type relay struct {
	t         *testing.T
	server    *httptest.Server
	pool      *pgxpool.Pool
	registry  *instances.Registry
	wellKnown *published
	phone     *phone
}

func newRelay(t *testing.T, clientIPHeader string) *relay {
	t.Helper()
	pool := relaydbtest.NewMigratedPool(t)
	wellKnown := &published{keys: map[string][]byte{}}
	registry := instances.NewRegistry(pool, wellKnown, clock.System{})
	box, err := tokenbox.New(bytes.Repeat([]byte{9}, 32))
	require.NoError(t, err)
	handleService := handles.NewService(handles.Dependencies{
		Pool: pool, Instances: registry, Box: box, Clock: clock.System{},
		Apps: handles.Apps{handles.PlatformAPNs: {"chat.nexus.app"}, handles.PlatformFCM: {"chat.nexus.app"}},
	})
	fake := &phone{}
	logger := slog.New(slog.DiscardHandler)
	deliverer := delivery.NewService(delivery.Dependencies{
		Handles: handleService, Senders: map[string]delivery.Sender{handles.PlatformAPNs: fake, handles.PlatformFCM: fake},
		Clock: clock.System{}, Logger: logger,
	})
	server := httptest.NewServer(New(Dependencies{
		Registry: registry, Handles: handleService, Deliverer: deliverer,
		Clock: clock.System{}, Logger: logger, ClientIPHeader: clientIPHeader,
	}))
	t.Cleanup(server.Close)
	return &relay{t: t, server: server, pool: pool, registry: registry, wellKnown: wellKnown, phone: fake}
}

// instance is a Nexus Chat instance talking to the relay.
type instance struct {
	domain  string
	public  ed25519.PublicKey
	private ed25519.PrivateKey
}

func newInstance(t *testing.T, domain string) instance {
	t.Helper()
	public, private, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)
	return instance{domain: domain, public: public, private: private}
}

func (key instance) keyID() string { return base64.RawURLEncoding.EncodeToString(key.public) }

func (key instance) registration() map[string]any {
	timestamp := time.Now().Unix()
	proof := ed25519.Sign(key.private, instances.RegistrationMessage(key.domain, key.public, timestamp))
	return map[string]any{
		"domain": key.domain, "public_key": key.keyID(), "timestamp": timestamp,
		"proof": base64.RawURLEncoding.EncodeToString(proof),
	}
}

// join publishes the instance's key at its domain and registers it.
func (relay *relay) join(key instance) {
	relay.wellKnown.mutex.Lock()
	relay.wellKnown.keys[key.domain] = key.public
	relay.wellKnown.mutex.Unlock()
	status, body := relay.call(http.MethodPost, "/v1/instances", key.registration(), nil)
	require.Equal(relay.t, http.StatusOK, status, body)
}

type response map[string]any

// call sends a JSON request; prepare may sign it or add headers.
func (relay *relay) call(method string, path string, body any, prepare func(*http.Request)) (int, response) {
	relay.t.Helper()
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		require.NoError(relay.t, err)
		reader = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(relay.t.Context(), method, relay.server.URL+path, reader)
	require.NoError(relay.t, err)
	request.Header.Set("Content-Type", "application/json")
	if prepare != nil {
		prepare(request)
	}
	reply, err := relay.server.Client().Do(request)
	require.NoError(relay.t, err)
	defer func() { _ = reply.Body.Close() }()
	decoded := response{}
	raw, err := io.ReadAll(reply.Body)
	require.NoError(relay.t, err)
	if len(raw) > 0 {
		require.NoError(relay.t, json.Unmarshal(raw, &decoded), string(raw))
	}
	decoded["retry-after-header"] = reply.Header.Get("Retry-After")
	return reply.StatusCode, decoded
}

func signedBy(key instance) func(*http.Request) {
	return func(request *http.Request) {
		if err := httpsignature.Sign(request, key.private, key.keyID()); err != nil {
			panic(err) // only in tests: a signing failure is a broken test
		}
	}
}

func bearer(secret string) func(*http.Request) {
	return func(request *http.Request) { request.Header.Set("Authorization", "Bearer "+secret) }
}

// device registers a phone's token for home and returns handle and secret.
func (relay *relay) device(home instance, token string) (string, string) {
	relay.t.Helper()
	status, body := relay.call(http.MethodPost, "/v1/handles", map[string]any{
		"platform": "apns", "push_token": token, "instance_public_key": home.keyID(), "app_id": "chat.nexus.app",
	}, nil)
	require.Equal(relay.t, http.StatusCreated, status, body)
	return body["handle"].(string), body["secret"].(string)
}

func pushTo(handles ...string) map[string]any {
	pushes := make([]map[string]any, len(handles))
	for index, handle := range handles {
		pushes[index] = map[string]any{"handle": handle, "payload": "AQID"}
	}
	return map[string]any{"pushes": pushes}
}

// results sends a signed push batch and returns its per-item results.
func (relay *relay) results(sender instance, batch map[string]any) []any {
	relay.t.Helper()
	status, body := relay.call(http.MethodPost, "/v1/push", batch, signedBy(sender))
	require.Equal(relay.t, http.StatusOK, status, body)
	return body["results"].([]any)
}

func rejected(code string) map[string]any {
	return map[string]any{"accepted": false, "error": code}
}

var accepted = map[string]any{"accepted": true}
