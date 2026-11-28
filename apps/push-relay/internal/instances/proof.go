package instances

import (
	"crypto/ed25519"
	"encoding/base64"
	"errors"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// proofLabel starts every registration proof, so a signature made for
// another purpose with the same key can never pass as one.
const proofLabel = "nexus-chat-relay-register"

// ProofWindow is how far a registration's timestamp may be from the relay's
// clock. It stops a captured registration from being replayed later.
const ProofWindow = 5 * time.Minute

// Errors returned by [Registry.Register].
var (
	ErrDomainInvalid    = errors.New("the domain must be a DNS name, optionally with a port")
	ErrKeyInvalid       = errors.New("the public key must be a 32-byte Ed25519 key")
	ErrProofInvalid     = errors.New("the proof signature does not match the domain, key and time")
	ErrProofStale       = errors.New("the proof timestamp is more than five minutes from the relay's clock")
	ErrKeyNotPublished  = errors.New("the domain's /.well-known/nexus-chat does not list this push key")
	ErrKeyInUse         = errors.New("this key is already registered for another domain")
	ErrInstanceUnknown  = errors.New("no instance is registered with this key")
	ErrBlockKindInvalid = errors.New("a block applies to a key or a domain")
)

// RegistrationMessage returns the bytes an instance signs to register:
//
//	"nexus-chat-relay-register\n" domain "\n" base64url(key) "\n" timestamp
//
// with the key unpadded and the timestamp in decimal Unix seconds. Newlines
// separate the fields because none of them can contain one, so two
// different registrations can never produce the same message.
func RegistrationMessage(domain string, publicKey []byte, timestamp int64) []byte {
	parts := []string{
		proofLabel,
		domain,
		base64.RawURLEncoding.EncodeToString(publicKey),
		strconv.FormatInt(timestamp, 10),
	}
	return []byte(strings.Join(parts, "\n"))
}

// KeyID is how a key is named in a request's signature (the keyid of
// RFC 9421 §2.3): the unpadded base64url form of the public key.
func KeyID(publicKey []byte) string {
	return base64.RawURLEncoding.EncodeToString(publicKey)
}

// checkProof verifies a registration's signature and freshness.
func checkProof(registration Registration, now time.Time) error {
	if len(registration.PublicKey) != ed25519.PublicKeySize {
		return ErrKeyInvalid
	}
	signedAt := time.Unix(registration.Timestamp, 0)
	if signedAt.Before(now.Add(-ProofWindow)) || signedAt.After(now.Add(ProofWindow)) {
		return ErrProofStale
	}
	message := RegistrationMessage(registration.Domain, registration.PublicKey, registration.Timestamp)
	if !ed25519.Verify(registration.PublicKey, message, registration.Proof) {
		return ErrProofInvalid
	}
	return nil
}

// checkDomain accepts a lowercase DNS name with an optional port. IP
// addresses are refused: the official relay needs a domain (spec §3.4).
func checkDomain(domain string) error {
	parsed, err := url.Parse("https://" + domain)
	if err != nil || parsed.Host != domain || parsed.User != nil || len(domain) > 253 {
		return ErrDomainInvalid
	}
	if !dnsName(parsed.Hostname()) || !portOrNone(domain, parsed.Port()) {
		return ErrDomainInvalid
	}
	return nil
}

// dnsName accepts a lowercase name with at least one dot that is not an IP
// address.
func dnsName(host string) bool {
	return host != "" && host == strings.ToLower(host) && net.ParseIP(host) == nil && strings.Contains(host, ".")
}

// portOrNone accepts no port, or a port from 1 to 65535. A trailing colon
// with no port is refused.
func portOrNone(domain string, port string) bool {
	if port == "" && !strings.Contains(domain, ":") {
		return true
	}
	number, err := strconv.Atoi(port)
	return err == nil && number >= 1 && number <= 65535
}
