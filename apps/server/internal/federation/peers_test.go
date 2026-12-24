package federation

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestCacheLifetimesFollowCacheControl(t *testing.T) {
	cases := map[string]time.Duration{
		"":                    defaultCache,
		"max-age=60":          time.Minute,
		"public, max-age=120": 2 * time.Minute,
		"MAX-AGE=999999":      maximumCache,
		"max-age=soon":        defaultCache,
		"max-age=-5":          defaultCache,
		"no-store, private":   defaultCache,
	}
	for header, want := range cases {
		assert.Equal(t, want, lifetime(header), header)
	}
}

func TestTheDirectoryCachesAndRefreshesSparingly(t *testing.T) {
	w := newWorld(t)
	w.cacheCtl = "max-age=60"
	_, err := w.directory.Lookup(t.Context(), "home.example")
	require.NoError(t, err)
	_, err = w.directory.Refresh(t.Context(), "home.example")
	require.NoError(t, err)
	assert.Equal(t, int32(1), w.fetches.Load(), "a refresh within a minute uses the cache")

	w.clock.now = w.clock.now.Add(61 * time.Second)
	peer, err := w.directory.Lookup(t.Context(), "home.example")
	require.NoError(t, err)
	assert.Equal(t, int32(2), w.fetches.Load(), "expired")
	assert.Equal(t, "https://home.example/federation/v1", peer.APIBase)
	assert.Equal(t, "wss://home.example/livekit", peer.LiveKitURL)
	assert.Len(t, peer.Keys, 1, "keys of other algorithms are ignored")
}

func TestDocumentsThatDoNotFederateAreRefused(t *testing.T) {
	documents := map[string]string{
		"not json":         `{`,
		"another protocol": `{"protocol":"other","versions":["1"],"api_base":"https://x.example/f"}`,
		"another version":  `{"protocol":"nexus-chat-federation","versions":["2"],"api_base":"https://x.example/f"}`,
		"plain http":       `{"protocol":"nexus-chat-federation","versions":["1"],"api_base":"http://x.example/f"}`,
	}
	for name, document := range documents {
		t.Run(name, func(t *testing.T) {
			server := httptest.NewTLSServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
				_, _ = response.Write([]byte(document))
			}))
			defer server.Close()
			directory := NewDirectory(server.Client(), &fixedClock{now: time.Now()})
			directory.discoveryURL = func(string) string { return server.URL }

			_, err := directory.Lookup(t.Context(), "x.example")

			assert.ErrorIs(t, err, ErrUnreachable)
		})
	}
}

func TestUnreachableInstancesAreReported(t *testing.T) {
	missing := httptest.NewTLSServer(http.NotFoundHandler())
	defer missing.Close()
	directory := NewDirectory(missing.Client(), &fixedClock{now: time.Now()})
	directory.discoveryURL = func(string) string { return missing.URL }
	_, err := directory.Lookup(t.Context(), "x.example")
	require.ErrorIs(t, err, ErrUnreachable)

	directory.discoveryURL = func(string) string { return "https://127.0.0.1:1/" }
	_, err = directory.Lookup(t.Context(), "x.example")
	require.ErrorIs(t, err, ErrUnreachable)

	directory.discoveryURL = func(string) string { return "::bad" }
	_, err = directory.Lookup(t.Context(), "x.example")
	require.ErrorIs(t, err, ErrUnreachable)

	client := NewClient(ClientOptions{Identity: Identity{Domain: fixedDomain("home.example")}, Directory: directory, HTTP: missing.Client(), Policies: &policies{}})
	response, err := client.Do(t.Context(), "x.example", Request{Method: http.MethodGet, Path: "/"})
	if response != nil {
		_ = response.Body.Close()
	}
	assert.ErrorIs(t, err, ErrUnreachable)
}

func TestTheReplayCacheForgetsOldNonces(t *testing.T) {
	cache := newReplays()
	start := time.Now()
	assert.True(t, cache.first("a.example", "n", start))
	assert.False(t, cache.first("a.example", "n", start.Add(time.Minute)))
	assert.True(t, cache.first("b.example", "n", start.Add(time.Minute)), "nonces are per instance")
	assert.True(t, cache.first("a.example", "n", start.Add(replayWindow+time.Second)), "remembered ten minutes")
	assert.True(t, cache.first("c.example", "m", start.Add(3*replayWindow)))
	assert.Len(t, cache.seen, 1, "old entries are swept")
}
