package push

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/aazam476/nexus-chat/libs/httpsignature"
)

// relayTimeout bounds one request to the relay.
const relayTimeout = 20 * time.Second

// RefusedError is a refusal from the relay: its stable code, its message
// and, for a blocked instance, the operator's reason.
type RefusedError struct {
	Status  int
	Code    string `json:"error"`
	Message string `json:"message"`
	Reason  string `json:"reason"`
}

func (refused *RefusedError) Error() string {
	return fmt.Sprintf("the push relay refused the request (%d %s): %s", refused.Status, refused.Code, refused.Message)
}

// relayPush is one push in a batch (§2.3).
type relayPush struct {
	Handle     string `json:"handle"`
	Priority   string `json:"priority"`
	CollapseID string `json:"collapse_id,omitempty"`
	TTLSeconds int    `json:"ttl_seconds"`
	Payload    string `json:"payload"`
}

// relayResult is the relay's answer for one push.
type relayResult struct {
	Accepted bool   `json:"accepted"`
	Error    string `json:"error"`
	Reason   string `json:"reason"`
}

// RelayClient talks to the push relay, signing every request with the
// instance's push key (RFC 9421, libs/httpsignature).
type RelayClient struct {
	baseURL string
	key     ed25519.PrivateKey
	client  *http.Client
}

// NewRelayClient returns a client for the relay at baseURL.
func NewRelayClient(baseURL string, key ed25519.PrivateKey, client *http.Client) *RelayClient {
	return &RelayClient{baseURL: baseURL, key: key, client: client}
}

// KeyID is the push key as the relay names it: unpadded base64url.
func KeyID(key ed25519.PublicKey) string {
	return base64.RawURLEncoding.EncodeToString(key)
}

func (relay *RelayClient) publicKey() ed25519.PublicKey {
	return relay.key.Public().(ed25519.PublicKey) //nolint:forcetypeassert // an Ed25519 private key's public half is always this type
}

// call sends a signed JSON request and decodes a 2xx
// answer into reply (when not nil). Other answers become a RefusedError.
// relayRequest is one call to the relay.
type relayRequest struct {
	method string
	path   string
	body   any
}

func (relay *RelayClient) call(ctx context.Context, call relayRequest, reply any) error {
	method, path, body := call.method, call.path, call.body
	ctx, cancel := context.WithTimeout(ctx, relayTimeout)
	defer cancel()
	var encoded []byte
	if body != nil {
		var err error
		if encoded, err = json.Marshal(body); err != nil {
			return fmt.Errorf("encoding relay request: %w", err)
		}
	}
	request, err := http.NewRequestWithContext(ctx, method, relay.baseURL+path, bytes.NewReader(encoded))
	if err != nil {
		return fmt.Errorf("building relay request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	if err := httpsignature.Sign(request, relay.key, KeyID(relay.publicKey())); err != nil {
		return fmt.Errorf("signing relay request: %w", err)
	}
	response, err := relay.client.Do(request)
	if err != nil {
		return fmt.Errorf("calling the push relay: %w", err)
	}
	defer func() { _ = response.Body.Close() }() // read-only; nothing to report
	return readRelayAnswer(response, reply)
}

func readRelayAnswer(response *http.Response, reply any) error {
	limited := io.LimitReader(response.Body, 1<<20)
	if response.StatusCode/100 != 2 {
		refused := &RefusedError{Status: response.StatusCode}
		if json.NewDecoder(limited).Decode(refused) != nil || refused.Code == "" {
			refused.Code, refused.Message = "http_"+strconv.Itoa(response.StatusCode), response.Status
		}
		return refused
	}
	if reply == nil {
		return nil
	}
	if err := json.NewDecoder(limited).Decode(reply); err != nil {
		return fmt.Errorf("reading the push relay's answer: %w", err)
	}
	return nil
}

// Register registers the instance's push key for domain (§2.1). The relay
// checks the key against this instance's /.well-known/nexus-chat.
func (relay *RelayClient) Register(ctx context.Context, domain string, now time.Time) error {
	public := relay.publicKey()
	timestamp := now.Unix()
	proof := ed25519.Sign(relay.key, RegistrationMessage(domain, public, timestamp))
	return relay.call(ctx, relayRequest{http.MethodPost, "/v1/instances", map[string]any{
		"domain": domain, "public_key": KeyID(public), "timestamp": timestamp,
		"proof": base64.RawURLEncoding.EncodeToString(proof),
	}}, nil)
}

// Send delivers a batch and returns one result per push.
func (relay *RelayClient) Send(ctx context.Context, pushes []relayPush) ([]relayResult, error) {
	var reply struct {
		Results []relayResult `json:"results"`
	}
	if err := relay.call(ctx, relayRequest{http.MethodPost, "/v1/push", map[string]any{"pushes": pushes}}, &reply); err != nil {
		return nil, err
	}
	if len(reply.Results) != len(pushes) {
		return nil, errors.New("the push relay answered for a different number of pushes")
	}
	return reply.Results, nil
}

// DeleteHandle deletes a handle at the relay. A handle the relay does not
// know is already gone, which counts as done.
func (relay *RelayClient) DeleteHandle(ctx context.Context, handle string) error {
	err := relay.call(ctx, relayRequest{http.MethodDelete, "/v1/handles/" + handle, nil}, nil)
	var refused *RefusedError
	if errors.As(err, &refused) && refused.Status == http.StatusNotFound {
		return nil
	}
	return err
}
