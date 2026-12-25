package federation

import (
	"bytes"
	"crypto/sha256"
	"crypto/x509"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aazam476/nexus-chat/apps/server/internal/platform/publicnet"
)

// trusting are options for a client that trusts server's certificate.
func trusting(server *httptest.Server, allowPrivate bool) NetworkOptions {
	roots := x509.NewCertPool()
	roots.AddCert(server.Certificate())
	return NetworkOptions{Roots: roots, AllowPrivate: allowPrivate}
}

func TestPeersCannotSendThisServerIntoItsOwnNetwork(t *testing.T) {
	var asked atomic.Int32
	internal := httptest.NewTLSServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { asked.Add(1) }))
	defer internal.Close()
	client := NewHTTPClient(trusting(internal, false))

	w := newWorld(t)
	w.directory.peers["evil.example"] = cached{peer: Peer{Domain: "evil.example", APIBase: internal.URL}, expires: w.clock.now.Add(time.Hour)}
	w.client.http = client
	_, err := w.client.Do(t.Context(), "evil.example", Request{Method: http.MethodPost, Path: "/act"}) //nolint:bodyclose // there is no answer
	require.ErrorIs(t, err, ErrUnreachable)
	require.ErrorIs(t, err, publicnet.ErrNotPublic)
	_, err = w.client.Stream(t.Context(), "evil.example", Request{Method: http.MethodPost, Path: "/act"}) //nolint:bodyclose // there is no answer
	require.ErrorIs(t, err, publicnet.ErrNotPublic)

	directory := NewDirectory(client, w.clock)
	directory.discoveryURL = func(string) string { return internal.URL }
	_, err = directory.Lookup(t.Context(), "evil.example")
	require.ErrorIs(t, err, publicnet.ErrNotPublic)
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, internal.URL, nil)
	require.NoError(t, err)
	_, err = w.client.Transport().RoundTrip(request) //nolint:bodyclose // there is no answer
	require.ErrorIs(t, err, publicnet.ErrNotPublic, "calls go through the same transport")

	assert.Zero(t, asked.Load(), "nothing reached the internal server")
}

func TestPeersCannotRedirectThisServer(t *testing.T) {
	var asked atomic.Int32
	internal := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, _ *http.Request) {
		asked.Add(1)
		_, _ = io.WriteString(writer, "internal secret")
	}))
	defer internal.Close()
	for _, status := range []int{http.StatusMovedPermanently, http.StatusSeeOther, http.StatusTemporaryRedirect, http.StatusPermanentRedirect} {
		evil := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			http.Redirect(writer, request, internal.URL+"/latest/meta-data/", status)
		}))
		// Even where private addresses are allowed.
		client := NewHTTPClient(trusting(evil, true))
		w := newWorld(t)
		w.directory.peers["evil.example"] = cached{peer: Peer{Domain: "evil.example", APIBase: evil.URL}, expires: w.clock.now.Add(time.Hour)}
		w.client.http = client

		_, err := w.client.Stream(t.Context(), "evil.example", Request{Method: http.MethodPost, Path: "/act"}) //nolint:bodyclose // there is no answer
		require.ErrorIs(t, err, ErrUnreachable)
		require.ErrorIs(t, err, errRedirect)
		directory := NewDirectory(client, w.clock)
		directory.discoveryURL = func(string) string { return evil.URL }
		_, err = directory.Lookup(t.Context(), "evil.example")
		require.ErrorIs(t, err, errRedirect)
		evil.Close()
	}
	assert.Zero(t, asked.Load(), "nothing reached the internal server")
}

// trickle answers with parts, the pause between them each time.
func trickle(w *world, parts int, pause time.Duration) {
	peer := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		for range parts {
			_, _ = io.WriteString(writer, "part ")
			_ = http.NewResponseController(writer).Flush()
			select {
			case <-time.After(pause):
			case <-request.Context().Done():
			}
		}
	}))
	w.t.Cleanup(peer.Close)
	w.directory.peers["slow.example"] = cached{peer: Peer{Domain: "slow.example", APIBase: peer.URL}, expires: w.clock.now.Add(time.Hour)}
	w.client.http = peer.Client()
}

func TestARelayedAnswerTakesAsLongAsItKeepsComing(t *testing.T) {
	w := newWorld(t)
	w.client.exchange, w.client.stall = 100*time.Millisecond, 2*time.Second
	trickle(w, 8, 40*time.Millisecond)

	relayed, err := w.client.Stream(t.Context(), "slow.example", Request{Method: http.MethodGet, Path: "/act"})
	require.NoError(t, err)
	body, err := io.ReadAll(relayed.Body)
	require.NoError(t, err)
	require.NoError(t, relayed.Body.Close())
	assert.Equal(t, strings.Repeat("part ", 8), string(body), "far longer than an exchange may take")

	bounded, err := w.client.Do(t.Context(), "slow.example", Request{Method: http.MethodGet, Path: "/users/ada"})
	require.NoError(t, err)
	_, err = io.ReadAll(bounded.Body)
	require.Error(t, err, "an ordinary exchange is bounded, its body included")
	require.NoError(t, bounded.Body.Close())
}

func TestARelayedAnswerThatStopsComingFails(t *testing.T) {
	w := newWorld(t)
	w.client.stall = 50 * time.Millisecond
	trickle(w, 2, time.Minute)

	relayed, err := w.client.Stream(t.Context(), "slow.example", Request{Method: http.MethodGet, Path: "/act"})
	require.NoError(t, err)
	defer func() { _ = relayed.Body.Close() }()
	started := time.Now()
	_, err = io.ReadAll(relayed.Body)

	require.Error(t, err)
	assert.Less(t, time.Since(started), 10*time.Second)
}

func TestAFileIsSentSignedAndCheckedAtItsEnd(t *testing.T) {
	file := []byte(strings.Repeat("ciphertext ", 300_000)) // over the Basic profile's 1 MiB
	w := newWorld(t)
	var received []byte
	var readErr error
	var headers http.Header
	var length int64
	peer := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		caller, err := w.verifier.VerifyHead(request)
		if err != nil {
			writer.WriteHeader(http.StatusUnauthorized)
			return
		}
		w.received = append(w.received, caller)
		headers, length = request.Header.Clone(), request.ContentLength
		received, readErr = io.ReadAll(request.Body)
	}))
	defer peer.Close()
	w.directory.peers["files.example"] = cached{peer: Peer{Domain: "files.example", APIBase: peer.URL}, expires: w.clock.now.Add(time.Hour)}
	w.client.http = peer.Client()
	send := func(digest [sha256.Size]byte) int {
		response, err := w.client.Stream(t.Context(), "files.example", Request{
			Method: http.MethodPost, Path: "/act?method=POST", Actor: "ada",
			File: &File{Content: bytes.NewReader(file), Size: int64(len(file)), SHA256: digest},
		})
		require.NoError(t, err)
		require.NoError(t, response.Body.Close())
		return response.StatusCode
	}

	assert.Equal(t, http.StatusOK, send(sha256.Sum256(file)))
	require.NoError(t, readErr)
	assert.True(t, bytes.Equal(file, received))
	assert.Equal(t, int64(len(file)), length)
	assert.Equal(t, "application/octet-stream", headers.Get("Content-Type"))
	assert.Equal(t, []Caller{{Domain: "home.example", Actor: "ada"}}, w.received)

	send(sha256.Sum256([]byte("another file")))
	require.Error(t, readErr, "the body is not the one that was signed")
}
