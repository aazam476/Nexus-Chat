package federation

import (
	"context"
	"crypto/ed25519"
	"errors"
	"net/http"
	"regexp"
	"strings"

	"github.com/aazam476/nexus-chat/libs/httpsignature"

	"github.com/aazam476/nexus-chat/apps/server/internal/platform/clock"
)

// Why an incoming request was refused.
var (
	// ErrDenied: the federation policy does not allow the sender (403 federation_denied).
	ErrDenied = errors.New("federation: the sending instance is not allowed")
	// ErrUnauthenticated: no valid signature from the sender's published keys (401).
	ErrUnauthenticated = errors.New("federation: the request is not signed by the sending instance")
	// ErrReplayed: the request's nonce was used before (401).
	ErrReplayed = errors.New("federation: the request was already received")
	// ErrBadActor: Nexus-Actor names a user of another instance, or is malformed (403).
	ErrBadActor = errors.New("federation: an instance acts only for its own users")
)

// domainPattern is a lowercase DNS name with at least one dot, as in the
// admin's federation lists.
var domainPattern = regexp.MustCompile(`^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])?$`)

// usernamePattern is a local username, as on every instance.
var usernamePattern = regexp.MustCompile(`^[a-z0-9_.]{3,32}$`)

// Caller is who sent a verified request.
type Caller struct {
	// Domain is the sending instance.
	Domain string
	// Actor is the username, on Domain, of the user the request acts for;
	// empty when the instance acts for itself.
	Actor string
}

// Verifier checks incoming federation requests.
type Verifier struct {
	directory *Directory
	policies  Policies
	clock     clock.Clock
	replays   *replays
	// discover overrides the directory in tests that verify without a network.
	discover func(ctx context.Context, domain string, refresh bool) (Peer, error)
}

// NewVerifier returns a verifier that finds senders' keys in directory.
func NewVerifier(directory *Directory, policies Policies, now clock.Clock) *Verifier {
	verifier := &Verifier{directory: directory, policies: policies, clock: now, replays: newReplays()}
	verifier.discover = func(ctx context.Context, domain string, refresh bool) (Peer, error) {
		if refresh {
			return directory.Refresh(ctx, domain)
		}
		return directory.Lookup(ctx, domain)
	}
	return verifier
}

// Verify checks req: the policy first, so a denied instance costs no
// crypto work, then the signature against the sender's published keys,
// then the nonce and the actor. It reads the body only for a sender whose
// signature is good.
func (verifier *Verifier) Verify(req *http.Request) (Caller, error) {
	return verifier.verify(req, httpsignature.Federation().Verify)
}

// VerifyHead is Verify for a file of any size, without reading it: the body
// then ends in an error when it is not the one the sender signed, so
// nothing read from it may take effect before its end.
func (verifier *Verifier) VerifyHead(req *http.Request) (Caller, error) {
	return verifier.verify(req, httpsignature.Federation().VerifyHead)
}

// signatureCheck is Verify or VerifyHead of the signature profile.
type signatureCheck func(req *http.Request, lookup httpsignature.KeyLookup) (httpsignature.Details, error)

func (verifier *Verifier) verify(req *http.Request, check signatureCheck) (Caller, error) {
	origin := req.Header.Get("Nexus-Origin")
	if !domainPattern.MatchString(origin) {
		return Caller{}, ErrUnauthenticated
	}
	policy, err := verifier.policies.Federation(req.Context())
	if err != nil {
		return Caller{}, err
	}
	if !allowed(policy, origin) {
		return Caller{}, ErrDenied
	}
	details, err := check(req, verifier.keysOf(req.Context(), origin))
	if err != nil {
		return Caller{}, errors.Join(ErrUnauthenticated, err)
	}
	if !verifier.replays.first(origin, details.Nonce, verifier.clock.Now()) {
		return Caller{}, ErrReplayed
	}
	actor, err := actorOf(req.Header.Get("Nexus-Actor"), origin)
	if err != nil {
		return Caller{}, err
	}
	return Caller{Domain: origin, Actor: actor}, nil
}

// keysOf finds a keyid among origin's keys, fetching its document again
// once when the key is not in the cached one.
func (verifier *Verifier) keysOf(ctx context.Context, origin string) httpsignature.KeyLookup {
	return func(keyID string) (ed25519.PublicKey, error) {
		for _, refresh := range []bool{false, true} {
			peer, err := verifier.discover(ctx, origin, refresh)
			if err != nil {
				return nil, err
			}
			if key, found := peer.Keys[keyID]; found {
				return key, nil
			}
		}
		return nil, httpsignature.ErrUnknownKey
	}
}

// actorOf parses Nexus-Actor: "-" for the instance itself, or
// "@name@domain" for one of origin's own users.
func actorOf(header, origin string) (string, error) {
	if header == "-" {
		return "", nil
	}
	name, domain, found := strings.Cut(strings.TrimPrefix(header, "@"), "@")
	if !strings.HasPrefix(header, "@") || !found || domain != origin || !usernamePattern.MatchString(name) {
		return "", ErrBadActor
	}
	return name, nil
}
