package httpsignature

import (
	"crypto/ed25519"
	"crypto/sha256"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type keys struct {
	public  ed25519.PublicKey
	private ed25519.PrivateKey
}

func newKeys(t testing.TB) keys {
	t.Helper()
	public, private, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)
	return keys{public, private}
}

func request(t *testing.T, body string) *http.Request {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "https://relay.example.com/v1/push", strings.NewReader(body))
	return req
}

func knows(id string, key ed25519.PublicKey) KeyLookup {
	return func(keyID string) (ed25519.PublicKey, error) {
		if keyID != id {
			return nil, ErrUnknownKey
		}
		return key, nil
	}
}

func TestASignedRequestVerifies(t *testing.T) {
	home := newKeys(t)
	req := request(t, `{"pushes":[]}`)
	require.NoError(t, Sign(req, home.private, "home.example"))
	assert.Contains(t, req.Header.Get("Signature-Input"), `keyid="home.example"`)
	assert.True(t, strings.HasPrefix(req.Header.Get("Content-Digest"), "sha-256=:"))

	keyID, err := Verify(req, knows("home.example", home.public))
	require.NoError(t, err)
	assert.Equal(t, "home.example", keyID)
	body, err := io.ReadAll(req.Body)
	require.NoError(t, err)
	assert.JSONEq(t, `{"pushes":[]}`, string(body), "the body is still there to read")
}

func TestTamperingIsRefused(t *testing.T) {
	home, other := newKeys(t), newKeys(t)
	sign := func(body string) *http.Request {
		req := request(t, body)
		require.NoError(t, Sign(req, home.private, "home.example"))
		return req
	}

	changedBody := sign(`{"pushes":[1]}`)
	changedBody.Body = io.NopCloser(strings.NewReader(`{"pushes":[2]}`))
	_, err := Verify(changedBody, knows("home.example", home.public))
	require.ErrorIs(t, err, ErrInvalid, "the digest no longer matches")

	changedDigest := sign(`{"pushes":[1]}`)
	changedDigest.Body = io.NopCloser(strings.NewReader(`{"pushes":[2]}`))
	setDigest(changedDigest, sha256.Sum256([]byte(`{"pushes":[2]}`)))
	_, err = Verify(changedDigest, knows("home.example", home.public))
	require.ErrorIs(t, err, ErrInvalid, "the signature covers the digest")

	changedPath := sign("{}")
	changedPath.URL.Path = "/v1/handles/h_1"
	_, err = Verify(changedPath, knows("home.example", home.public))
	require.ErrorIs(t, err, ErrInvalid)

	otherKey := sign("{}")
	_, err = Verify(otherKey, knows("home.example", other.public))
	require.ErrorIs(t, err, ErrInvalid, "signed by another instance's key")

	_, err = Verify(sign("{}"), knows("other.example", home.public))
	require.ErrorIs(t, err, ErrUnknownKey)

	_, err = Verify(request(t, "{}"), knows("home.example", home.public))
	require.ErrorIs(t, err, ErrUnsigned)
}

func TestOldSignaturesAreRefused(t *testing.T) {
	home := newKeys(t)
	req := request(t, "{}")
	require.NoError(t, Sign(req, home.private, "home.example"))
	created := time.Now().Add(-10 * time.Minute).Unix()
	input := req.Header.Get("Signature-Input")
	i := strings.Index(input, "created=")
	end := strings.IndexAny(input[i:], ";")
	if end < 0 {
		end = len(input) - i
	}
	req.Header.Set("Signature-Input", input[:i]+"created="+formatInt(created)+input[i+end:])
	_, err := Verify(req, knows("home.example", home.public))
	require.ErrorIs(t, err, ErrInvalid)
}

func formatInt(value int64) string {
	digits := []byte{}
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	return string(digits)
}

func TestBodiesHaveALimit(t *testing.T) {
	home := newKeys(t)
	req := request(t, strings.Repeat("x", MaximumBody+1))
	require.ErrorIs(t, Sign(req, home.private, "home.example"), ErrTooLarge)
	require.NoError(t, Sign(request(t, strings.Repeat("x", MaximumBody)), home.private, "home.example"), "exactly the limit")

	ok := request(t, "{}")
	require.NoError(t, Sign(ok, home.private, "home.example"))
	ok.Body = io.NopCloser(strings.NewReader(strings.Repeat("x", MaximumBody+1)))
	_, err := Verify(ok, knows("home.example", home.public))
	require.ErrorIs(t, err, ErrTooLarge)
	require.ErrorIs(t, err, ErrInvalid)

	broken := request(t, "{}")
	require.NoError(t, Sign(broken, home.private, "home.example"))
	broken.Body = io.NopCloser(failingReader{})
	_, err = Verify(broken, knows("home.example", home.public))
	require.Error(t, err)
	require.Error(t, Sign(&http.Request{Method: http.MethodPost, Header: http.Header{}, Body: io.NopCloser(failingReader{})}, home.private, "x"))

	noBody := httptest.NewRequestWithContext(t.Context(), http.MethodDelete, "https://relay.example.com/v1/handles/h_1", nil)
	noBody.Body = nil
	require.NoError(t, Sign(noBody, home.private, "home.example"))
	_, err = Verify(noBody, knows("home.example", home.public))
	require.NoError(t, err)
}

type failingReader struct{}

func (failingReader) Read([]byte) (int, error) { return 0, errors.New("broken") }

func TestBadKeysAndRequestsAreRefused(t *testing.T) {
	home := newKeys(t)
	require.Error(t, Sign(request(t, "{}"), home.private[:10], "home.example"), "a truncated private key")

	signed := request(t, "{}")
	require.NoError(t, Sign(signed, home.private, "home.example"))
	_, err := Verify(signed, func(string) (ed25519.PublicKey, error) { return home.public[:10], nil })
	require.ErrorIs(t, err, ErrInvalid, "a truncated public key")

	require.ErrorContains(t, Sign(request(t, "{}"), home.private, "naïve\n"), "signing the request",
		"a keyid that is not a structured-field string")
}
