package federation

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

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
	// File is a body too large to hold in memory, in place of Body.
	File *File
	// ID makes retries idempotent (Nexus-Request-Id); a new one when empty.
	ID string
}

// File is a request body on disk. Whoever made it removes it once the
// request has its answer.
type File struct {
	Content io.ReaderAt
	Size    int64
	// SHA256 is Content's digest, which the signature covers.
	SHA256 [sha256.Size]byte
}

// attach makes file the body of req.
func (file *File) attach(req *http.Request) {
	req.GetBody = func() (io.ReadCloser, error) {
		return io.NopCloser(io.NewSectionReader(file.Content, 0, file.Size)), nil
	}
	req.Body, _ = req.GetBody() // it cannot fail, see above
	req.ContentLength = file.Size
	req.Header.Set("Content-Type", "application/octet-stream")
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
	// exchange and stall are exchangeTimeout and stallTimeout, except in tests.
	exchange time.Duration
	stall    time.Duration
}

// NewClient returns a client.
func NewClient(options ClientOptions) *Client {
	return &Client{
		identity: options.Identity, directory: options.Directory, http: options.HTTP, policies: options.Policies,
		exchange: exchangeTimeout, stall: stallTimeout,
	}
}

// Do sends request to domain and returns the peer's response, whose body
// the caller closes. All of it, reading the body included, has 15 seconds.
func (client *Client) Do(ctx context.Context, domain string, request Request) (*http.Response, error) {
	bounded, cancel := context.WithTimeout(ctx, client.exchange)
	return client.answered(bounded, cancel, domain, request)
}

// Stream is Do for the relay, which passes answers and files of any size
// on: it takes as long as the bytes keep coming.
func (client *Client) Stream(ctx context.Context, domain string, request Request) (*http.Response, error) {
	open, cancel := context.WithCancel(ctx)
	response, err := client.answered(open, cancel, domain, request)
	if err != nil {
		return nil, err
	}
	response.Body = &answerBody{ReadCloser: response.Body, cancel: cancel, stall: client.stall}
	return response, nil
}

// answered sends request in ctx, which cancel ends: at once when there is
// no answer, otherwise when the answer's body is closed.
func (client *Client) answered(ctx context.Context, cancel context.CancelFunc, domain string, request Request) (*http.Response, error) {
	response, err := client.send(ctx, domain, request)
	if err != nil {
		cancel()
		return nil, err
	}
	response.Body = &answerBody{ReadCloser: response.Body, cancel: cancel}
	return response, nil
}

// send signs request and sends it to domain.
func (client *Client) send(ctx context.Context, domain string, request Request) (*http.Response, error) {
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
	return exchange(client.http, req)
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
	if request.File != nil {
		request.File.attach(req)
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
	if err := client.sign(req, request.File); err != nil {
		return nil, err
	}
	return req, nil
}

// sign signs req, whose body is file unless that is nil.
func (client *Client) sign(req *http.Request, file *File) error {
	public := client.identity.Key.Public().(ed25519.PublicKey) //nolint:forcetypeassert // an Ed25519 private key's public half is always this type
	signer := httpsignature.Signer{Key: client.identity.Key, KeyID: KeyID(public), Nonce: rand.Text()}
	if file != nil {
		return httpsignature.Federation().SignFile(req, signer, file.SHA256)
	}
	return httpsignature.Federation().Sign(req, signer.Key, signer.KeyID, signer.Nonce)
}
