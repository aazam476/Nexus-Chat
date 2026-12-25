package httpsignature

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"hash"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/yaronf/httpsign"
)

// Name is the signature's label in the Signature and Signature-Input headers.
const Name = "nexus"

// Window is how far a signature's created time may be from the verifier's clock.
const Window = 5 * time.Minute

// MaximumBody is the largest body the Basic profile signs or verifies.
const MaximumBody = 1 << 20

// MaximumFederationBody is the largest body the Federation profile holds in
// memory: as much as an instance's own API takes in one request. SignFile
// and VerifyHead have no limit.
const MaximumFederationBody = 16 << 20

// Errors from Verify.
var (
	ErrUnsigned   = errors.New("the request has no signature in this profile")
	ErrUnknownKey = errors.New("the signing key is not known")
	ErrInvalid    = errors.New("the signature or content digest does not verify")
	// ErrTooLarge is the ErrInvalid of a body over the profile's limit.
	ErrTooLarge = fmt.Errorf("%w: the body is too large", ErrInvalid)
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

// setDigest adds the Content-Digest of a body whose SHA-256 is digest.
func setDigest(req *http.Request, digest [sha256.Size]byte) {
	req.Header.Set("Content-Digest", "sha-256=:"+base64.StdEncoding.EncodeToString(digest[:])+":")
}

// readBody reads the request's body, at most limit bytes, and puts it back.
func readBody(req *http.Request, limit int64) ([]byte, error) {
	if req.Body == nil {
		req.Body = http.NoBody
	}
	body, err := io.ReadAll(io.LimitReader(req.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("reading the body: %w", err)
	}
	if int64(len(body)) > limit {
		return nil, ErrTooLarge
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

// checkDigest checks a body of at most limit bytes against its
// Content-Digest and puts the body back.
func checkDigest(req *http.Request, limit int64) error {
	body, err := readBody(req, limit)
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

// checkedBody is a body that ends in ErrInvalid, not io.EOF, when what was
// read does not have the digest its signature covers.
type checkedBody struct {
	io.ReadCloser
	read     hash.Hash
	expected []byte
}

// Read reads the body and checks its digest at the end.
func (body *checkedBody) Read(buffer []byte) (int, error) {
	count, err := body.ReadCloser.Read(buffer)
	body.read.Write(buffer[:count])
	if errors.Is(err, io.EOF) && !bytes.Equal(body.read.Sum(nil), body.expected) {
		return count, ErrInvalid
	}
	return count, err //nolint:wrapcheck // a reader's errors, io.EOF above all, pass through as they are
}

// checkLater replaces the body with one that checks its Content-Digest as
// it is read. The header must hold a SHA-256 alone, as Sign and SignFile
// write it.
func checkLater(req *http.Request) error {
	header := strings.Join(req.Header.Values("Content-Digest"), ", ")
	encoded, named := strings.CutPrefix(header, "sha-256=:")
	encoded, closed := strings.CutSuffix(encoded, ":")
	expected, err := base64.StdEncoding.DecodeString(encoded)
	if !named || !closed || err != nil || len(expected) != sha256.Size {
		return ErrInvalid
	}
	if req.Body == nil {
		req.Body = http.NoBody
	}
	req.Body = &checkedBody{ReadCloser: req.Body, read: sha256.New(), expected: expected}
	return nil
}
