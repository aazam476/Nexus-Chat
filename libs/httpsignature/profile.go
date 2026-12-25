package httpsignature

import (
	"crypto/ed25519"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/yaronf/httpsign"
)

// Profile is a signature profile: the method, authority, path and content
// digest, plus what Profile adds. Push to the relay uses Basic; federation
// uses Federation.
type Profile struct {
	// Headers are more headers the signature covers; every one must be sent.
	Headers []string
	// Query covers the query string as well as the path.
	Query bool
	// Nonce makes every signature carry a nonce, so a verifier can refuse replays.
	Nonce bool
	// Body is the largest body Sign and Verify take, which hold it in memory.
	Body int64
}

// Basic is the profile Sign and Verify use: no query, headers or nonce.
func Basic() Profile { return Profile{Body: MaximumBody} }

// Federation is the server-to-server profile (docs/federation-protocol.md
// §4): it also covers the query, the sending instance, the user it acts for
// and the request's ID, and carries a nonce.
func Federation() Profile {
	return Profile{
		Headers: []string{"nexus-origin", "nexus-actor", "nexus-request-id"}, Query: true, Nonce: true, Body: MaximumFederationBody,
	}
}

// Details is what a verified signature says about itself.
type Details struct {
	KeyID   string
	Created time.Time
	// Nonce is empty in profiles without one.
	Nonce string
}

// ErrMissingHeader means a header the profile covers was not sent.
var ErrMissingHeader = errors.New("a header the signature covers is missing")

// fields are what the profile's signature covers.
func (profile Profile) fields() httpsign.Fields {
	names := []string{"@method", "@authority", "@path"}
	if profile.Query {
		names = append(names, "@query")
	}
	names = append(names, "content-digest")
	return httpsign.Headers(append(names, profile.Headers...)...)
}

// present checks that every covered header was sent.
func (profile Profile) present(req *http.Request) error {
	for _, header := range profile.Headers {
		if req.Header.Get(header) == "" {
			return fmt.Errorf("%w: %s", ErrMissingHeader, header)
		}
	}
	return nil
}

// Signer is whose signature a request gets.
type Signer struct {
	Key   ed25519.PrivateKey
	KeyID string
	// Nonce is used in profiles with one, and must then not be empty.
	Nonce string
}

// Sign signs req in the profile with key, naming keyID; nonce is used in
// profiles with one, and must then not be empty.
func (profile Profile) Sign(req *http.Request, key ed25519.PrivateKey, keyID string, nonce string) error {
	body, err := readBody(req, profile.Body)
	if err != nil {
		return err
	}
	return profile.SignFile(req, Signer{Key: key, KeyID: keyID, Nonce: nonce}, sha256.Sum256(body))
}

// SignFile signs req, whose body has the SHA-256 digest, without reading
// the body, so it can be of any size.
func (profile Profile) SignFile(req *http.Request, signer Signer, digest [sha256.Size]byte) error {
	if len(signer.Key) != ed25519.PrivateKeySize {
		return errors.New("the signing key must be a 64-byte Ed25519 private key")
	}
	if profile.Nonce && signer.Nonce == "" {
		return errors.New("this profile signs with a nonce")
	}
	if err := profile.present(req); err != nil {
		return err
	}
	setDigest(req, digest)
	config := httpsign.NewSignConfig().SignCreated(true).SetKeyID(signer.KeyID).SetSchemeFromRequest(https)
	if profile.Nonce {
		config = config.SetNonce(signer.Nonce)
	}
	// The constructor fails only for a nil key, ruled out above.
	messageSigner, _ := httpsign.NewEd25519Signer(signer.Key, config, profile.fields())
	input, signature, err := httpsign.SignRequest(Name, *messageSigner, req)
	if err != nil {
		return fmt.Errorf("signing the request: %w", err)
	}
	req.Header.Set("Signature-Input", input)
	req.Header.Set("Signature", signature)
	return nil
}

// Verify checks req's signature in the profile and its content digest, and
// returns what the signature says. req's body is read and restored, but
// only once the signature has been found good.
func (profile Profile) Verify(req *http.Request, lookup KeyLookup) (Details, error) {
	details, err := profile.verifyHeaders(req, lookup)
	if err != nil {
		return Details{}, err
	}
	if err := checkDigest(req, profile.Body); err != nil {
		return Details{}, err
	}
	return details, nil
}

// VerifyHead is Verify for a body of any size, which it does not read: the
// body then ends in ErrInvalid, not io.EOF, when it does not match its
// digest. Nothing read from it may take effect before its end.
func (profile Profile) VerifyHead(req *http.Request, lookup KeyLookup) (Details, error) {
	details, err := profile.verifyHeaders(req, lookup)
	if err != nil {
		return Details{}, err
	}
	if err := checkLater(req); err != nil {
		return Details{}, err
	}
	return details, nil
}

// verifyHeaders checks the signature, which covers the Content-Digest but
// not the body itself.
func (profile Profile) verifyHeaders(req *http.Request, lookup KeyLookup) (Details, error) {
	details, err := profile.claimed(req)
	if err != nil {
		return Details{}, err
	}
	key, err := lookup(*details.KeyID)
	if err != nil {
		return Details{}, err
	}
	if err := profile.verifySignature(req, key); err != nil {
		return Details{}, err
	}
	verified := Details{KeyID: *details.KeyID, Created: *details.Created}
	if details.Nonce != nil {
		verified.Nonce = *details.Nonce
	}
	return verified, nil
}

// claimed is what the signature says about itself before it is verified, or
// why it is not one in this profile.
func (profile Profile) claimed(req *http.Request) (*httpsign.MessageDetails, error) {
	details, err := httpsign.RequestDetails(Name, req)
	if err != nil || details.KeyID == nil || details.Created == nil {
		return nil, ErrUnsigned
	}
	if profile.Nonce && (details.Nonce == nil || *details.Nonce == "") {
		return nil, ErrUnsigned
	}
	if profile.present(req) != nil {
		return nil, ErrInvalid
	}
	return details, nil
}

// verifySignature checks the signature itself, its covered components and its time.
func (profile Profile) verifySignature(req *http.Request, key ed25519.PublicKey) error {
	// crypto/ed25519 panics on a key of the wrong length.
	if len(key) != ed25519.PublicKeySize {
		return ErrInvalid
	}
	config := httpsign.NewVerifyConfig().SetVerifyCreated(true).SetNotOlderThan(Window).SetNotNewerThan(Window).
		SetSchemeFromRequest(https).SetAllowedAlgs([]string{"ed25519"})
	// The constructor fails only for a nil key, ruled out above.
	verifier, _ := httpsign.NewEd25519Verifier(key, config, profile.fields())
	if httpsign.VerifyRequest(Name, *verifier, req) != nil {
		return ErrInvalid
	}
	return nil
}
