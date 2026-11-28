package delivery

import (
	"context"
	"errors"
	"time"
)

// MaximumPayload is the largest payload the relay forwards, before base64
// (§2.4). Base64 makes it about 4,096 bytes, the APNs and FCM data limit.
const MaximumPayload = 3072

// MaximumBatch is how many pushes one request may carry.
const MaximumBatch = 500

// Error codes in a push result (§2.3).
const (
	ErrorHandleUnknown       = "handle_unknown"
	ErrorHandleWrongInstance = "handle_wrong_instance"
	ErrorRateLimited         = "rate_limited"
	ErrorPayloadTooLarge     = "payload_too_large"
	ErrorInstanceBlocked     = "instance_blocked"
	// ErrorDeliveryFailed means APNs or FCM did not take the push for a
	// reason other than a bad token. The instance may retry later.
	ErrorDeliveryFailed = "delivery_failed"
)

// Push is one push an instance asks the relay to send.
type Push struct {
	Handle string
	// High priority wakes the device to show a notification; normal is for
	// silent updates such as a badge change.
	High       bool
	CollapseID string
	TTL        time.Duration
	Payload    []byte
}

// Result is the outcome of one Push. An empty Error means it was accepted.
type Result struct {
	Error string
	// RetryAfter is set with ErrorRateLimited.
	RetryAfter time.Duration
	// Reason is the operator's reason, set with ErrorInstanceBlocked.
	Reason string
}

// Message is what a Sender delivers to one device.
type Message struct {
	Token      string
	AppID      string
	High       bool
	CollapseID string
	// Expiration is when the platform should stop trying to deliver.
	Expiration time.Time
	Payload    []byte
}

// ErrTokenRejected means the platform says the token is no longer valid
// (APNs 410 Unregistered or BadDeviceToken, FCM UNREGISTERED). The relay
// deletes the handles that use it.
var ErrTokenRejected = errors.New("the platform rejected the push token")

// Sender delivers messages for one platform: APNs or FCM.
type Sender interface {
	Send(ctx context.Context, message Message) error
}
