package federation

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"

	"github.com/google/uuid"

	"github.com/aazam476/nexus-chat/libs/httpsignature"
)

// Request is one call to another instance's federation API.
type Request struct {
	Method string
	// Path is under the peer's api_base, such as "/act".
	Path string
	// Actor is the local username the request acts for; empty for the instance.
	Actor string
	// Body is JSON, or nil.
	Body []byte
	// ID makes retries idempotent (Nexus-Request-Id); a new one when empty.
	ID string
}

// ErrNoDomain means this instance has no domain yet, so it cannot federate.
var ErrNoDomain = errors.New("federation: this instance has no domain set")

// Identity is what this instance signs with.
type Identity struct {
	// Domain returns this instance's domain (Nexus-Origin), which the admin can change.
	Domain func(ctx context.Context) (string, error)
	Key    ed25519.PrivateKey
}

// KeyID is how a federation key is named in signatures and discovery: the
// public key itself, unpadded base64url.
func KeyID(key ed25519.PublicKey) string {
	return base64.RawURLEncoding.EncodeToString(key)
}

// ClientOptions configure a Client.
type ClientOptions struct {
	// Identity is what requests are signed as.
	Identity Identity
	// Directory finds the peers requests go to.
	Directory *Directory
	HTTP      *http.Client
	// Policies is the admin's federation policy, which outgoing requests obey too.
	Policies Policies
}

// Client sends signed requests to other instances.
type Client struct {
	identity  Identity
	directory *Directory
	http      *http.Client
	policies  Policies
}

// NewClient returns a client.
func NewClient(options ClientOptions) *Client {
	return &Client{identity: options.Identity, directory: options.Directory, http: options.HTTP, policies: options.Policies}
}

// Do sends request to domain and returns the peer's response, whose body the caller closes.
func (client *Client) Do(ctx context.Context, domain string, request Request) (*http.Response, error) {
	origin, err := client.reachable(ctx, domain)
	if err != nil {
		return nil, err
	}
	peer, err := client.directory.Lookup(ctx, domain)
	if err != nil {
		return nil, err
	}
	req, err := client.signed(ctx, origin, peer, request)
	if err != nil {
		return nil, err
	}
	response, err := client.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrUnreachable, err)
	}
	return response, nil
}

// Check reports why this instance may not talk to domain, or nil when it may.
func (client *Client) Check(ctx context.Context, domain string) error {
	_, err := client.reachable(ctx, domain)
	return err
}

// Transport is how requests reach other instances, trusting what they do.
func (client *Client) Transport() http.RoundTripper {
	if client.http.Transport == nil {
		return http.DefaultTransport
	}
	return client.http.Transport
}

// reachable returns this instance's domain if it may talk to domain.
func (client *Client) reachable(ctx context.Context, domain string) (string, error) {
	origin, err := client.identity.Domain(ctx)
	if err != nil {
		return "", err
	}
	if origin == "" {
		return "", ErrNoDomain
	}
	policy, err := client.policies.Federation(ctx)
	if err != nil {
		return "", err
	}
	if !allowed(policy, domain) || domain == origin || !domainPattern.MatchString(domain) {
		return "", ErrDenied
	}
	return origin, nil
}

// signed builds and signs the HTTP request.
func (client *Client) signed(ctx context.Context, origin string, peer Peer, request Request) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, request.Method, peer.APIBase+request.Path, bytes.NewReader(request.Body))
	if err != nil {
		return nil, fmt.Errorf("federation: building the request: %w", err)
	}
	if request.Body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	id := request.ID
	if id == "" {
		id = uuid.Must(uuid.NewV7()).String()
	}
	actor := "-"
	if request.Actor != "" {
		actor = "@" + request.Actor + "@" + origin
	}
	req.Header.Set("Nexus-Origin", origin)
	req.Header.Set("Nexus-Actor", actor)
	req.Header.Set("Nexus-Request-Id", id)
	public := client.identity.Key.Public().(ed25519.PublicKey) //nolint:forcetypeassert // an Ed25519 private key's public half is always this type
	if err := httpsignature.Federation().Sign(req, client.identity.Key, KeyID(public), rand.Text()); err != nil {
		return nil, err
	}
	return req, nil
}
