package httpsignature

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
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
