package httpsignature

import (
	"bytes"
	"crypto/ed25519"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/yaronf/httpsign"
)

// Name is the signature's label in the Signature and Signature-Input headers.
const Name = "nexus"

// Window is how far a signature's created time may be from the verifier's clock.
const Window = 5 * time.Minute

// MaximumBody is the largest body this profile signs or verifies.
const MaximumBody = 1 << 20

// Errors from Verify.
var (
	ErrUnsigned   = errors.New("the request has no signature in this profile")
	ErrUnknownKey = errors.New("the signing key is not known")
	ErrInvalid    = errors.New("the signature or content digest does not verify")
)

// https is the scheme the profile assumes: servers talk over TLS, often
// terminated in front of the service, which then sees plain HTTP.
func https(*http.Request) string { return "https" }

// Sign adds Content-Digest, Signature-Input and Signature headers to req in
// the Basic profile, signed with key and naming keyID. req's body is read
// and restored.
func Sign(req *http.Request, key ed25519.PrivateKey, keyID string) error {
	return Basic().Sign(req, key, keyID, "")
}

// setDigest adds the body's Content-Digest.
func setDigest(req *http.Request) error {
	body, err := readBody(req)
	if err != nil {
		return err
	}
	reader := io.NopCloser(bytes.NewReader(body))
	// GenerateContentDigestHeader fails only for an algorithm it does not
	// know, and SHA-256 is one it always knows.
	digest, _ := httpsign.GenerateContentDigestHeader(&reader, []string{httpsign.DigestSha256})
	req.Header.Set("Content-Digest", digest)
	return nil
}

// readBody reads the request's body, at most MaximumBody, and puts it back.
func readBody(req *http.Request) ([]byte, error) {
	if req.Body == nil {
		req.Body = http.NoBody
	}
	body, err := io.ReadAll(io.LimitReader(req.Body, MaximumBody+1))
	if err != nil {
		return nil, fmt.Errorf("reading the body: %w", err)
	}
	if len(body) > MaximumBody {
		return nil, ErrInvalid
	}
	req.Body = io.NopCloser(bytes.NewReader(body))
	return body, nil
}

// KeyLookup finds the public key a keyid names, or ErrUnknownKey.
type KeyLookup func(keyID string) (ed25519.PublicKey, error)

// Verify checks req's signature in the Basic profile and its content digest,
// and returns the keyid whose key signed it. req's body is read and restored.
func Verify(req *http.Request, lookup KeyLookup) (string, error) {
	details, err := Basic().Verify(req, lookup)
	return details.KeyID, err
}

// checkDigest checks the body against its Content-Digest and puts the body back.
func checkDigest(req *http.Request) error {
	body, err := readBody(req)
	if err != nil {
		return err
	}
	reader := io.NopCloser(bytes.NewReader(body))
	if httpsign.ValidateContentDigestHeader(req.Header.Values("Content-Digest"), &reader, []string{httpsign.DigestSha256}) != nil {
		return ErrInvalid
	}
	req.Body = io.NopCloser(bytes.NewReader(body))
	return nil
}
