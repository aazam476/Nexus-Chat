package federation

import (
	"context"
	"crypto/ed25519"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aazam476/nexus-chat/apps/server/internal/instanceconfig"
)

func fixedDomain(domain string) func(context.Context) (string, error) {
	return func(context.Context) (string, error) { return domain, nil }
}

type fixedClock struct{ now time.Time }

func (clock *fixedClock) Now() time.Time { return clock.now }

type policies struct {
	policy instanceconfig.FederationPolicy
}

func (p *policies) Federation(context.Context) (instanceconfig.FederationPolicy, error) {
	return p.policy, nil
}

// world is two instances: home.example, which signs, and other.example,
// which verifies. Both are TLS servers in this process.
type world struct {
	t         *testing.T
	homeKey   ed25519.PrivateKey
	published []ed25519.PublicKey
	fetches   atomic.Int32
	cacheCtl  string
	discovery *httptest.Server
	other     *httptest.Server
	clock     *fixedClock
	policy    *policies
	sending   *policies // home.example's own policy
	verifier  *Verifier
	client    *Client
	received  []Caller
	refusals  []error
	directory *Directory
}

func newWorld(t *testing.T) *world {
	t.Helper()
	_, key, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)
	w := &world{t: t, homeKey: key, clock: &fixedClock{now: time.Now()}, policy: &policies{policy: instanceconfig.FederationPolicy{Mode: instanceconfig.FederationOpen}}}
	w.sending = &policies{policy: instanceconfig.FederationPolicy{Mode: instanceconfig.FederationOpen}}
	w.published = []ed25519.PublicKey{key.Public().(ed25519.PublicKey)} //nolint:forcetypeassert // always this type
	w.discovery = httptest.NewTLSServer(http.HandlerFunc(w.serveDiscovery))
	t.Cleanup(w.discovery.Close)
	w.other = httptest.NewTLSServer(http.HandlerFunc(w.serveOther))
	t.Cleanup(w.other.Close)
	w.directory = NewDirectory(w.discovery.Client(), w.clock)
	w.directory.discoveryURL = func(domain string) string { return w.discovery.URL + "/" + domain }
	w.verifier = NewVerifier(w.directory, w.policy, w.clock)
	w.client = NewClient(ClientOptions{Identity: Identity{Domain: fixedDomain("home.example"), Key: key}, Directory: w.directory, HTTP: w.other.Client(), Policies: w.sending})
	return w
}

// serveDiscovery answers for both instances: home.example's keys, and
// other.example's API at the other TLS server.
func (w *world) serveDiscovery(response http.ResponseWriter, request *http.Request) {
	w.fetches.Add(1)
	keys := []map[string]string{}
	for _, key := range w.published {
		keys = append(keys, map[string]string{"keyid": KeyID(key), "alg": "ed25519", "public_key": KeyID(key)})
	}
	keys = append(keys, map[string]string{"keyid": "rsa-1", "alg": "rsa", "public_key": "AAAA"})
	base := "https://home.example/federation/v1"
	if request.URL.Path == "/other.example" {
		base = w.other.URL + "/federation/v1/"
	}
	if w.cacheCtl != "" {
		response.Header().Set("Cache-Control", w.cacheCtl)
	}
	_ = json.NewEncoder(response).Encode(map[string]any{
		"protocol": "nexus-chat-federation", "versions": []string{"1"}, "api_base": base,
		"client_base": "https://home.example", "keys": keys, "voice": map[string]string{"livekit_url": "wss://home.example/livekit"},
	})
}

func (w *world) serveOther(response http.ResponseWriter, request *http.Request) {
	caller, err := w.verifier.Verify(request)
	if err != nil {
		w.refusals = append(w.refusals, err)
		response.WriteHeader(http.StatusUnauthorized)
		return
	}
	body, _ := io.ReadAll(request.Body)
	w.received = append(w.received, caller)
	_, _ = response.Write(body)
}

// sent is a response that was read in full.
type sent struct {
	status int
	body   string
}

func (w *world) send(request Request) sent {
	w.t.Helper()
	response, err := w.client.Do(w.t.Context(), "other.example", request)
	require.NoError(w.t, err)
	defer func() { _ = response.Body.Close() }()
	body, err := io.ReadAll(response.Body)
	require.NoError(w.t, err)
	return sent{status: response.StatusCode, body: string(body)}
}

func TestASignedRequestReachesAnotherInstance(t *testing.T) {
	w := newWorld(t)

	response := w.send(Request{Method: http.MethodPost, Path: "/act", Actor: "ada", Body: []byte(`{"x":1}`)})
	instance := w.send(Request{Method: http.MethodGet, Path: "/users/ada?full=1"})

	assert.Equal(t, http.StatusOK, response.status)
	assert.JSONEq(t, `{"x":1}`, response.body)
	assert.Equal(t, http.StatusOK, instance.status)
	assert.Equal(t, []Caller{{Domain: "home.example", Actor: "ada"}, {Domain: "home.example"}}, w.received)
	assert.Equal(t, int32(2), w.fetches.Load(), "each instance's document once, then the cache")
}

func TestThePolicyRefusesBeforeAnyCryptoWork(t *testing.T) {
	cases := map[string]instanceconfig.FederationPolicy{
		"closed":          {Mode: instanceconfig.FederationClosed},
		"blocked":         {Mode: instanceconfig.FederationOpen, Blocked: []string{"home.example"}},
		"not on the list": {Mode: instanceconfig.FederationAllowlist, Allowed: []string{"third.example"}},
	}
	for name, policy := range cases {
		t.Run(name, func(t *testing.T) {
			w := newWorld(t)
			w.policy.policy = policy

			response := w.send(Request{Method: http.MethodGet, Path: "/users/ada"})

			assert.Equal(t, http.StatusUnauthorized, response.status)
			require.Len(t, w.refusals, 1)
			require.ErrorIs(t, w.refusals[0], ErrDenied)
			assert.Equal(t, int32(1), w.fetches.Load(), "only the sender's own lookup of other.example")
		})
	}
	w := newWorld(t)
	w.policy.policy = instanceconfig.FederationPolicy{Mode: instanceconfig.FederationAllowlist, Allowed: []string{"home.example"}}
	assert.Equal(t, http.StatusOK, w.send(Request{Method: http.MethodGet, Path: "/users/ada"}).status)
}

func TestAReplayedRequestIsRefused(t *testing.T) {
	w := newWorld(t)
	peer, err := w.directory.Lookup(t.Context(), "other.example")
	require.NoError(t, err)
	request, err := w.client.signed(t.Context(), "home.example", peer, Request{Method: http.MethodPost, Path: "/act", Actor: "ada", Body: []byte("{}")})
	require.NoError(t, err)

	first, err := w.other.Client().Do(request.Clone(t.Context()))
	require.NoError(t, err)
	_ = first.Body.Close()
	again := request.Clone(t.Context())
	again.Body = io.NopCloser(jsonBody("{}"))
	second, err := w.other.Client().Do(again)
	require.NoError(t, err)
	_ = second.Body.Close()

	assert.Equal(t, http.StatusOK, first.StatusCode)
	assert.Equal(t, http.StatusUnauthorized, second.StatusCode)
	assert.ErrorIs(t, w.refusals[0], ErrReplayed)
}

func TestAnInstanceActsOnlyForItsOwnUsers(t *testing.T) {
	for _, actor := range []string{"@ada@third.example", "ada@home.example", "@A!@home.example", "@ada"} {
		t.Run(actor, func(t *testing.T) {
			_, err := actorOf(actor, "home.example")
			assert.ErrorIs(t, err, ErrBadActor)
		})
	}
	name, err := actorOf("@ada@home.example", "home.example")
	require.NoError(t, err)
	assert.Equal(t, "ada", name)
}

func TestUnsignedAndForgedRequestsAreRefused(t *testing.T) {
	w := newWorld(t)
	unsigned, err := http.NewRequestWithContext(t.Context(), http.MethodGet, w.other.URL+"/federation/v1/users/ada", nil)
	require.NoError(t, err)
	unsigned.Header.Set("Nexus-Origin", "home.example")
	response, err := w.other.Client().Do(unsigned)
	require.NoError(t, err)
	_ = response.Body.Close()
	noOrigin, err := http.NewRequestWithContext(t.Context(), http.MethodGet, w.other.URL+"/federation/v1/users/ada", nil)
	require.NoError(t, err)
	response, err = w.other.Client().Do(noOrigin)
	require.NoError(t, err)
	_ = response.Body.Close()

	_, forger, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)
	w.client.identity.Key = forger
	w.send(Request{Method: http.MethodGet, Path: "/users/ada"})

	require.Len(t, w.refusals, 3)
	for _, refusal := range w.refusals {
		assert.ErrorIs(t, refusal, ErrUnauthenticated)
	}
}

func TestANewKeyIsFetchedOnceItIsUsed(t *testing.T) {
	w := newWorld(t)
	w.send(Request{Method: http.MethodGet, Path: "/users/ada"})
	_, rotated, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)
	w.published = append(w.published, rotated.Public().(ed25519.PublicKey)) //nolint:forcetypeassert // always this type
	w.client.identity.Key = rotated
	w.clock.now = w.clock.now.Add(2 * time.Minute)

	response := w.send(Request{Method: http.MethodGet, Path: "/users/grace"})

	assert.Equal(t, http.StatusOK, response.status)
	assert.Equal(t, int32(3), w.fetches.Load(), "home.example's document again, for the new key")
}

func jsonBody(text string) io.Reader { return &stringReader{text: text} }

type stringReader struct {
	text string
	read bool
}

func (reader *stringReader) Read(buffer []byte) (int, error) {
	if reader.read {
		return 0, io.EOF
	}
	reader.read = true
	return copy(buffer, reader.text), nil
}

func TestAnInstanceWithoutADomainDoesNotFederate(t *testing.T) {
	w := newWorld(t)
	w.client.identity.Domain = fixedDomain("")
	response, err := w.client.Do(t.Context(), "other.example", Request{Method: http.MethodGet, Path: "/users/ada"})
	if response != nil {
		_ = response.Body.Close()
	}
	require.ErrorIs(t, err, ErrNoDomain)
	w.client.identity.Domain = func(context.Context) (string, error) { return "", errors.New("no database") }
	response, err = w.client.Do(t.Context(), "other.example", Request{Method: http.MethodGet, Path: "/users/ada"})
	if response != nil {
		_ = response.Body.Close()
	}
	require.Error(t, err)
}

func TestOutgoingRequestsObeyThePolicyToo(t *testing.T) {
	w := newWorld(t)
	for _, domain := range []string{"home.example", "not a domain", "blocked.example"} {
		w.sending.policy = instanceconfig.FederationPolicy{Mode: instanceconfig.FederationOpen, Blocked: []string{"blocked.example"}}
		response, err := w.client.Do(t.Context(), domain, Request{Method: http.MethodGet, Path: "/users/ada"})
		if response != nil {
			_ = response.Body.Close()
		}
		require.ErrorIs(t, err, ErrDenied, domain)
	}
	w.sending.policy = instanceconfig.FederationPolicy{Mode: instanceconfig.FederationClosed}
	response, err := w.client.Do(t.Context(), "other.example", Request{Method: http.MethodGet, Path: "/users/ada"})
	if response != nil {
		_ = response.Body.Close()
	}
	require.ErrorIs(t, err, ErrDenied)
	assert.Zero(t, w.fetches.Load(), "nothing is fetched for a denied instance")
}
