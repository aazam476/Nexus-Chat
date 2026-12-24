package httpsignature

import (
	"crypto/ed25519"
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
}

// Basic is the profile Sign and Verify use: no query, headers or nonce.
func Basic() Profile { return Profile{} }

// Federation is the server-to-server profile (docs/federation-protocol.md
// §4): it also covers the query, the sending instance, the user it acts for
// and the request's ID, and carries a nonce.
func Federation() Profile {
	return Profile{Headers: []string{"nexus-origin", "nexus-actor", "nexus-request-id"}, Query: true, Nonce: true}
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

// Sign signs req in the profile with key, naming keyID; nonce is used in
// profiles with one, and must then not be empty.
func (profile Profile) Sign(req *http.Request, key ed25519.PrivateKey, keyID string, nonce string) error {
	if len(key) != ed25519.PrivateKeySize {
		return errors.New("the signing key must be a 64-byte Ed25519 private key")
	}
	if profile.Nonce && nonce == "" {
		return errors.New("this profile signs with a nonce")
	}
	if err := profile.present(req); err != nil {
		return err
	}
	if err := setDigest(req); err != nil {
		return err
	}
	config := httpsign.NewSignConfig().SignCreated(true).SetKeyID(keyID).SetSchemeFromRequest(https).SetMaxBodySize(MaximumBody)
	if profile.Nonce {
		config = config.SetNonce(nonce)
	}
	// The constructor fails only for a nil key, ruled out above.
	signer, _ := httpsign.NewEd25519Signer(key, config, profile.fields())
	input, signature, err := httpsign.SignRequest(Name, *signer, req)
	if err != nil {
		return fmt.Errorf("signing the request: %w", err)
	}
	req.Header.Set("Signature-Input", input)
	req.Header.Set("Signature", signature)
	return nil
}

// Verify checks req's signature in the profile and its content digest, and
// returns what the signature says. req's body is read and restored.
func (profile Profile) Verify(req *http.Request, lookup KeyLookup) (Details, error) {
	details, err := profile.claimed(req)
	if err != nil {
		return Details{}, err
	}
	key, err := lookup(*details.KeyID)
	if err != nil {
		return Details{}, err
	}
	if err := checkDigest(req); err != nil {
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
		SetSchemeFromRequest(https).SetAllowedAlgs([]string{"ed25519"}).SetMaxBodySize(MaximumBody)
	// The constructor fails only for a nil key, ruled out above.
	verifier, _ := httpsign.NewEd25519Verifier(key, config, profile.fields())
	if httpsign.VerifyRequest(Name, *verifier, req) != nil {
		return ErrInvalid
	}
	return nil
}
