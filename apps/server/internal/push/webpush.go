package push

import (
	"context"
	"crypto/ecdsa"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"

	webpush "github.com/SherClockHolmes/webpush-go"
)

// errSubscriptionGone means the push service says the subscription no
// longer exists (HTTP 404 or 410, RFC 8030 §7.3); it is deleted.
var errSubscriptionGone = errors.New("the Web Push subscription is gone")

// subscription is a browser's or UnifiedPush distributor's endpoint and
// keys (RFC 8291).
type subscription struct {
	Endpoint string
	P256dh   []byte
	Auth     []byte
}

// WebPushSender encrypts payloads for a subscription (RFC 8291) and posts
// them to its push service, identified by the instance's VAPID key
// (RFC 8292).
type WebPushSender struct {
	publicKey  string
	privateKey string
	client     *http.Client
}

// NewWebPushSender returns a sender using the instance's VAPID key.
func NewWebPushSender(key *ecdsa.PrivateKey, client *http.Client) (*WebPushSender, error) {
	private, err := key.Bytes()
	if err != nil {
		return nil, fmt.Errorf("encoding the VAPID key: %w", err)
	}
	public, err := key.PublicKey.Bytes()
	if err != nil {
		return nil, fmt.Errorf("encoding the VAPID public key: %w", err)
	}
	return &WebPushSender{
		publicKey:  base64.RawURLEncoding.EncodeToString(public),
		privateKey: base64.RawURLEncoding.EncodeToString(private),
		client:     client,
	}, nil
}

// PublicKey is the application server key browsers subscribe with.
func (sender *WebPushSender) PublicKey() string {
	return sender.publicKey
}

// webPushMessage is one push to one subscription.
type webPushMessage struct {
	subscription subscription
	payload      []byte
	high         bool
	ttlSeconds   int
	// subject identifies the instance to push services (RFC 8292 §2.1).
	subject string
}

// Send delivers one message.
func (sender *WebPushSender) Send(ctx context.Context, message webPushMessage) error {
	urgency := webpush.UrgencyNormal
	if message.high {
		urgency = webpush.UrgencyHigh
	}
	response, err := webpush.SendNotificationWithContext(ctx, message.payload, &webpush.Subscription{
		Endpoint: message.subscription.Endpoint,
		Keys: webpush.Keys{
			P256dh: base64.RawURLEncoding.EncodeToString(message.subscription.P256dh),
			Auth:   base64.RawURLEncoding.EncodeToString(message.subscription.Auth),
		},
	}, &webpush.Options{
		HTTPClient: sender.client, Subscriber: message.subject, TTL: message.ttlSeconds, Urgency: urgency,
		VAPIDPublicKey: sender.publicKey, VAPIDPrivateKey: sender.privateKey,
	})
	if err != nil {
		return fmt.Errorf("sending Web Push: %w", err)
	}
	defer func() { _ = response.Body.Close() }() // read-only; nothing to report
	_, _ = io.Copy(io.Discard, io.LimitReader(response.Body, 4096))
	switch {
	case response.StatusCode == http.StatusNotFound || response.StatusCode == http.StatusGone:
		return errSubscriptionGone
	case response.StatusCode/100 != 2:
		return fmt.Errorf("the Web Push service returned HTTP %d", response.StatusCode)
	}
	return nil
}
