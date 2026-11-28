// Package apns sends pushes to Apple Push Notification service over its
// HTTP/2 API, authenticated with a token signed by the publisher's .p8 key
// (Apple: "Establishing a token-based connection to APNs").
//
// Start reading at [Sender.Send].
package apns

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	neturl "net/url"
	"strconv"

	"github.com/aazam476/nexus-chat/apps/push-relay/internal/clock"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/delivery"
)

// APNs endpoints.
const (
	ProductionURL = "https://api.push.apple.com"
	SandboxURL    = "https://api.sandbox.push.apple.com"
)

// placeholderTitle is shown only if the Notification Service Extension
// cannot decrypt the payload in time (docs/push-notifications.md §2.4).
const placeholderTitle = "New message"

// Config holds the publisher's APNs credentials.
type Config struct {
	// KeyPEM is the .p8 file's contents.
	KeyPEM []byte
	KeyID  string
	TeamID string
	// BaseURL is ProductionURL or SandboxURL (or a test server).
	BaseURL string
}

// Sender sends pushes to APNs. It is safe for concurrent use.
type Sender struct {
	client  *http.Client
	baseURL string
	tokens  *providerTokens
}

// New returns a Sender, or an error if the key cannot be read.
func New(config Config, client *http.Client, clock clock.Clock) (*Sender, error) {
	tokens, err := newProviderTokens(config, clock)
	if err != nil {
		return nil, err
	}
	return &Sender{client: client, baseURL: config.BaseURL, tokens: tokens}, nil
}

// Send delivers one message.
func (sender *Sender) Send(ctx context.Context, message delivery.Message) error {
	body, err := json.Marshal(notification(message))
	if err != nil {
		return fmt.Errorf("encoding APNs notification: %w", err)
	}
	url := sender.baseURL + "/3/device/" + neturl.PathEscape(message.Token)
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("building APNs request: %w", err)
	}
	token, err := sender.tokens.current()
	if err != nil {
		return err
	}
	setHeaders(request.Header, message, token)
	response, err := sender.client.Do(request)
	if err != nil {
		return fmt.Errorf("calling APNs: %w", err)
	}
	defer func() { _ = response.Body.Close() }() // read-only; nothing to report
	return outcome(response)
}

// notification is the APNs JSON body. A high-priority push is an alert with
// mutable-content, so the Notification Service Extension runs and replaces
// the placeholder with the decrypted message; a normal one is a silent
// background update. The payload travels in "p", still encrypted.
func notification(message delivery.Message) map[string]any {
	aps := map[string]any{"content-available": 1}
	if message.High {
		aps = map[string]any{"alert": map[string]string{"title": placeholderTitle}, "mutable-content": 1, "sound": "default"}
	}
	return map[string]any{"aps": aps, "p": base64.RawURLEncoding.EncodeToString(message.Payload)}
}

func setHeaders(header http.Header, message delivery.Message, token string) {
	header.Set("Authorization", "bearer "+token)
	header.Set("Content-Type", "application/json")
	header.Set("apns-topic", message.AppID)
	header.Set("apns-expiration", strconv.FormatInt(message.Expiration.Unix(), 10))
	if message.High {
		header.Set("apns-push-type", "alert")
		header.Set("apns-priority", "10")
	} else {
		header.Set("apns-push-type", "background")
		header.Set("apns-priority", "5")
	}
	if message.CollapseID != "" {
		header.Set("apns-collapse-id", message.CollapseID)
	}
}

// outcome reads APNs's answer. 410 and the bad-token reasons mean the device
// token is gone for good (Apple: "Handling notification responses from
// APNs").
func outcome(response *http.Response) error {
	if response.StatusCode == http.StatusOK {
		return nil
	}
	var failure struct {
		Reason string `json:"reason"`
	}
	// A body that is not JSON leaves Reason empty, which is still reported.
	_ = json.NewDecoder(io.LimitReader(response.Body, 4096)).Decode(&failure)
	if response.StatusCode == http.StatusGone || failure.Reason == "BadDeviceToken" ||
		failure.Reason == "Unregistered" || failure.Reason == "DeviceTokenNotForTopic" {
		return delivery.ErrTokenRejected
	}
	return fmt.Errorf("APNs returned HTTP %d %s", response.StatusCode, failure.Reason)
}
