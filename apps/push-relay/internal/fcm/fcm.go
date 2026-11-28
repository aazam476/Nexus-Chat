// Package fcm sends pushes as data-only messages through the Firebase Cloud
// Messaging HTTP v1 API, authenticated with the publisher's service account.
//
// Start reading at [Sender.Send].
package fcm

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/jwt"

	"github.com/aazam476/nexus-chat/apps/push-relay/internal/clock"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/delivery"
)

// ProductionURL is the FCM API.
const ProductionURL = "https://fcm.googleapis.com"

// messagingScope is the OAuth scope FCM sends need.
const messagingScope = "https://www.googleapis.com/auth/firebase.messaging"

// Sender sends pushes to FCM. It is safe for concurrent use.
type Sender struct {
	client   *http.Client
	endpoint string
	tokens   oauth2.TokenSource
	clock    clock.Clock
}

// serviceAccount is the part of a Google service account JSON key FCM needs.
type serviceAccount struct {
	ProjectID   string `json:"project_id"`
	ClientEmail string `json:"client_email"`
	PrivateKey  string `json:"private_key"`
	TokenURI    string `json:"token_uri"`
}

// New returns a Sender for the service account in accountJSON. baseURL is
// ProductionURL (or a test server). client is used for both token and send
// requests.
func New(accountJSON []byte, baseURL string, client *http.Client, clock clock.Clock) (*Sender, error) {
	var account serviceAccount
	if err := json.Unmarshal(accountJSON, &account); err != nil {
		return nil, fmt.Errorf("reading the FCM service account: %w", err)
	}
	if account.ProjectID == "" || account.ClientEmail == "" || account.PrivateKey == "" || account.TokenURI == "" {
		return nil, errors.New("the FCM service account needs project_id, client_email, private_key and token_uri")
	}
	config := &jwt.Config{
		Email: account.ClientEmail, PrivateKey: []byte(account.PrivateKey),
		TokenURL: account.TokenURI, Scopes: []string{messagingScope},
	}
	// The token source caches the access token and refreshes it shortly
	// before it expires.
	tokenContext := context.WithValue(context.Background(), oauth2.HTTPClient, client)
	return &Sender{
		client: client, endpoint: baseURL + "/v1/projects/" + account.ProjectID + "/messages:send",
		tokens: config.TokenSource(tokenContext), clock: clock,
	}, nil
}

// Send delivers one message.
func (sender *Sender) Send(ctx context.Context, message delivery.Message) error {
	body, err := json.Marshal(map[string]any{"message": sender.androidMessage(message)})
	if err != nil {
		return fmt.Errorf("encoding FCM message: %w", err)
	}
	token, err := sender.tokens.Token()
	if err != nil {
		return fmt.Errorf("getting FCM access token: %w", err)
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, sender.endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("building FCM request: %w", err)
	}
	request.Header.Set("Content-Type", "application/json")
	token.SetAuthHeader(request)
	response, err := sender.client.Do(request)
	if err != nil {
		return fmt.Errorf("calling FCM: %w", err)
	}
	defer func() { _ = response.Body.Close() }() // read-only; nothing to report
	return outcome(response)
}

// androidMessage is a data-only message, so the app's handler decrypts the
// payload and builds the notification itself (§2.4).
func (sender *Sender) androidMessage(message delivery.Message) map[string]any {
	priority := "NORMAL"
	if message.High {
		priority = "HIGH"
	}
	ttl := max(message.Expiration.Sub(sender.clock.Now()), 0) / time.Second
	android := map[string]any{
		"priority":                priority,
		"ttl":                     strconv.FormatInt(int64(ttl), 10) + "s",
		"restricted_package_name": message.AppID,
	}
	if message.CollapseID != "" {
		android["collapse_key"] = message.CollapseID
	}
	return map[string]any{
		"token":   message.Token,
		"data":    map[string]string{"p": base64.RawURLEncoding.EncodeToString(message.Payload)},
		"android": android,
	}
}

// outcome reads FCM's answer. UNREGISTERED (HTTP 404) means the token is gone
// for good (Firebase: "FCM error codes").
func outcome(response *http.Response) error {
	if response.StatusCode == http.StatusOK {
		return nil
	}
	var failure struct {
		Error struct {
			Status  string `json:"status"`
			Details []struct {
				ErrorCode string `json:"errorCode"`
			} `json:"details"`
		} `json:"error"`
	}
	// A body that is not JSON leaves the fields empty; the status is still
	// reported.
	_ = json.NewDecoder(io.LimitReader(response.Body, 16<<10)).Decode(&failure)
	if response.StatusCode == http.StatusNotFound {
		return delivery.ErrTokenRejected
	}
	for _, detail := range failure.Error.Details {
		if detail.ErrorCode == "UNREGISTERED" {
			return delivery.ErrTokenRejected
		}
	}
	return fmt.Errorf("FCM returned HTTP %d %s", response.StatusCode, failure.Error.Status)
}
