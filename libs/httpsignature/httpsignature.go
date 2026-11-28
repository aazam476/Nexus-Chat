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

// components are what the signature covers.
func components() httpsign.Fields {
	return httpsign.Headers("@method", "@authority", "@path", "content-digest")
}

// https is the scheme the profile assumes: servers talk over TLS, often
// terminated in front of the service, which then sees plain HTTP.
func https(*http.Request) string { return "https" }

// Sign adds Content-Digest, Signature-Input and Signature headers to req,
// signed with key and naming keyID. req's body is read and restored.
func Sign(req *http.Request, key ed25519.PrivateKey, keyID string) error {
	if len(key) != ed25519.PrivateKeySize {
		return errors.New("the signing key must be a 64-byte Ed25519 private key")
	}
	if err := setDigest(req); err != nil {
		return err
	}
	config := httpsign.NewSignConfig().SignCreated(true).SetKeyID(keyID).SetSchemeFromRequest(https).SetMaxBodySize(MaximumBody)
	// The constructor fails only for a nil key, ruled out above.
	signer, _ := httpsign.NewEd25519Signer(key, config, components())
	input, signature, err := httpsign.SignRequest(Name, *signer, req)
	if err != nil {
		return fmt.Errorf("signing the request: %w", err)
	}
	req.Header.Set("Signature-Input", input)
	req.Header.Set("Signature", signature)
	return nil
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

// Verify checks req's signature and content digest and returns the keyid
// whose key signed it. req's body is read and restored.
func Verify(req *http.Request, lookup KeyLookup) (string, error) {
	details, err := httpsign.RequestDetails(Name, req)
	if err != nil || details.KeyID == nil {
		return "", ErrUnsigned
	}
	key, err := lookup(*details.KeyID)
	if err != nil {
		return "", err
	}
	body, err := readBody(req)
	if err != nil {
		return "", err
	}
	reader := io.NopCloser(bytes.NewReader(body))
	if httpsign.ValidateContentDigestHeader(req.Header.Values("Content-Digest"), &reader, []string{httpsign.DigestSha256}) != nil {
		return "", ErrInvalid
	}
	req.Body = io.NopCloser(bytes.NewReader(body))
	if err := verifySignature(req, key); err != nil {
		return "", err
	}
	return *details.KeyID, nil
}

// verifySignature checks the signature itself, its covered components and its time.
func verifySignature(req *http.Request, key ed25519.PublicKey) error {
	// crypto/ed25519 panics on a key of the wrong length.
	if len(key) != ed25519.PublicKeySize {
		return ErrInvalid
	}
	config := httpsign.NewVerifyConfig().SetVerifyCreated(true).SetNotOlderThan(Window).SetNotNewerThan(Window).
		SetSchemeFromRequest(https).SetAllowedAlgs([]string{"ed25519"}).SetMaxBodySize(MaximumBody)
	// The constructor fails only for a nil key, ruled out above.
	verifier, _ := httpsign.NewEd25519Verifier(key, config, components())
	if httpsign.VerifyRequest(Name, *verifier, req) != nil {
		return ErrInvalid
	}
	return nil
}
