package httpsignature

import (
	"crypto/sha256"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/yaronf/httpsign"
)

func federationRequest(t *testing.T, target string) *http.Request {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, target, strings.NewReader(`{"room":"x"}`))
	req.Header.Set("Nexus-Origin", "home.example")
	req.Header.Set("Nexus-Actor", "@ada@home.example")
	req.Header.Set("Nexus-Request-Id", "0195f0e0-0000-7000-8000-000000000001")
	return req
}

func TestAFederationRequestVerifiesWithItsNonce(t *testing.T) {
	home := newKeys(t)
	req := federationRequest(t, "https://other.example/federation/v1/act?x=1")
	require.NoError(t, Federation().Sign(req, home.private, "home-1", "nonce-1"))

	details, err := Federation().Verify(req, knows("home-1", home.public))

	require.NoError(t, err)
	assert.Equal(t, "home-1", details.KeyID)
	assert.Equal(t, "nonce-1", details.Nonce)
	assert.False(t, details.Created.IsZero())
	assert.Contains(t, req.Header.Get("Signature-Input"), `"nexus-actor"`)
}

func TestAFederationSignatureCoversItsHeadersAndQuery(t *testing.T) {
	home := newKeys(t)
	changes := map[string]func(*http.Request){
		"the actor":   func(req *http.Request) { req.Header.Set("Nexus-Actor", "@grace@home.example") },
		"the origin":  func(req *http.Request) { req.Header.Set("Nexus-Origin", "evil.example") },
		"the request": func(req *http.Request) { req.Header.Set("Nexus-Request-Id", "another") },
		"the query":   func(req *http.Request) { req.URL.RawQuery = "x=2" },
		"a header gone": func(req *http.Request) {
			req.Header.Del("Nexus-Actor")
		},
	}
	for name, change := range changes {
		t.Run(name, func(t *testing.T) {
			req := federationRequest(t, "https://other.example/federation/v1/act?x=1")
			require.NoError(t, Federation().Sign(req, home.private, "home-1", "nonce-1"))
			change(req)

			_, err := Federation().Verify(req, knows("home-1", home.public))

			assert.ErrorIs(t, err, ErrInvalid)
		})
	}
}

func TestTheFederationProfileNeedsANonceAndItsHeaders(t *testing.T) {
	home := newKeys(t)
	req := federationRequest(t, "https://other.example/federation/v1/act")
	require.Error(t, Federation().Sign(req, home.private, "home-1", ""), "no nonce")
	req.Header.Del("Nexus-Request-Id")
	require.ErrorIs(t, Federation().Sign(req, home.private, "home-1", "nonce-1"), ErrMissingHeader)
	require.Error(t, Federation().Sign(req, home.private[:10], "home-1", "nonce-1"), "a short key")

	plain := federationRequest(t, "https://other.example/federation/v1/act")
	require.NoError(t, Sign(plain, home.private, "home-1"))
	_, err := Federation().Verify(plain, knows("home-1", home.public))
	assert.ErrorIs(t, err, ErrUnsigned, "a Basic signature has no nonce")
}

func TestFederationVerifyReportsUnknownKeysAndBadDigests(t *testing.T) {
	home := newKeys(t)
	req := federationRequest(t, "https://other.example/federation/v1/act")
	require.NoError(t, Federation().Sign(req, home.private, "home-1", "nonce-1"))

	_, err := Federation().Verify(req, knows("home-2", home.public))
	require.ErrorIs(t, err, ErrUnknownKey)

	req.Body = http.NoBody
	_, err = Federation().Verify(req, knows("home-1", home.public))
	require.ErrorIs(t, err, ErrInvalid)

	short := federationRequest(t, "https://other.example/federation/v1/act")
	require.NoError(t, Federation().Sign(short, home.private, "home-1", "nonce-1"))
	_, err = Federation().Verify(short, knows("home-1", home.public[:5]))
	assert.ErrorIs(t, err, ErrInvalid)
}

func TestTheFederationProfileTakesWhatAnAPITakes(t *testing.T) {
	home := newKeys(t)
	req := federationRequest(t, "https://other.example/federation/v1/act")
	req.Body = io.NopCloser(strings.NewReader(strings.Repeat("x", MaximumBody+1)))
	require.NoError(t, Federation().Sign(req, home.private, "home-1", "nonce-1"), "larger than the relay takes")
	_, err := Federation().Verify(req, knows("home-1", home.public))
	require.NoError(t, err)

	req.Body = io.NopCloser(strings.NewReader(strings.Repeat("x", MaximumFederationBody+1)))
	require.ErrorIs(t, Federation().Sign(req, home.private, "home-1", "nonce-1"), ErrTooLarge)
}

// unread is a body nothing may touch.
type unread struct{ t *testing.T }

func (body unread) Read([]byte) (int, error) {
	body.t.Error("the body was read")
	return 0, io.EOF
}

func (unread) Close() error { return nil }

func TestABadSignatureCostsNoBody(t *testing.T) {
	home, other := newKeys(t), newKeys(t)
	req := federationRequest(t, "https://other.example/federation/v1/act")
	require.NoError(t, Federation().Sign(req, home.private, "home-1", "nonce-1"))
	req.Body = unread{t}

	_, err := Federation().Verify(req, knows("home-1", other.public))
	require.ErrorIs(t, err, ErrInvalid)
	_, err = Federation().VerifyHead(req, knows("home-1", other.public))
	require.ErrorIs(t, err, ErrInvalid)
	_, err = Federation().VerifyHead(req, knows("home-1", home.public))
	require.NoError(t, err, "only the headers are checked")
}

func TestABodyOfAnySizeIsCheckedAsItIsRead(t *testing.T) {
	home := newKeys(t)
	file := strings.Repeat("ciphertext ", 200_000)
	signed := func(t *testing.T, sent string) *http.Request {
		t.Helper()
		req := federationRequest(t, "https://other.example/federation/v1/act")
		req.Body = unread{t}
		signer := Signer{Key: home.private, KeyID: "home-1", Nonce: "nonce-1"}
		require.NoError(t, Federation().SignFile(req, signer, sha256.Sum256([]byte(file))))
		req.Body = io.NopCloser(strings.NewReader(sent))
		_, err := Federation().VerifyHead(req, knows("home-1", home.public))
		require.NoError(t, err)
		return req
	}

	whole, err := io.ReadAll(signed(t, file).Body)
	require.NoError(t, err)
	assert.Equal(t, file, string(whole))
	for name, sent := range map[string]string{"changed": "C" + file[1:], "cut short": file[:len(file)-1], "longer": file + "x", "empty": ""} {
		t.Run(name, func(t *testing.T) {
			_, err := io.ReadAll(signed(t, sent).Body)
			assert.ErrorIs(t, err, ErrInvalid)
		})
	}
	nothing := signed(t, "")
	nothing.Body = nil
	_, err = Federation().VerifyHead(nothing, knows("home-1", home.public))
	require.NoError(t, err)
	_, err = io.ReadAll(nothing.Body)
	assert.ErrorIs(t, err, ErrInvalid)
}

func TestAStreamedBodyNeedsOneSHA256Digest(t *testing.T) {
	home := newKeys(t)
	for _, digest := range []string{
		"sha-512=:AAAA:", "sha-256=:AAAA:", "sha-256=:" + strings.Repeat("A", 43) + "=", "sha-256=:" + strings.Repeat("A", 42) + "*=:",
		"sha-256=:" + strings.Repeat("A", 43) + "=:, sha-512=:AAAA:",
	} {
		req := federationRequest(t, "https://other.example/federation/v1/act")
		req.Header.Set("Content-Digest", digest)
		signer, err := httpsign.NewEd25519Signer(home.private,
			httpsign.NewSignConfig().SignCreated(true).SetKeyID("home-1").SetSchemeFromRequest(https).SetNonce("nonce-1"), Federation().fields())
		require.NoError(t, err)
		input, signature, err := httpsign.SignRequest(Name, *signer, req)
		require.NoError(t, err)
		req.Header.Set("Signature-Input", input)
		req.Header.Set("Signature", signature)

		_, err = Federation().VerifyHead(req, knows("home-1", home.public))

		require.ErrorIs(t, err, ErrInvalid, digest)
	}
	twice := federationRequest(t, "https://other.example/federation/v1/act")
	twice.Header["Content-Digest"] = []string{"sha-256=:" + strings.Repeat("A", 43) + "=:", "sha-256=:" + strings.Repeat("A", 43) + "=:"}
	require.ErrorIs(t, checkLater(twice), ErrInvalid)
}
