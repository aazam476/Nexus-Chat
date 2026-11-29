package push

import (
	"github.com/google/uuid"
)

// The payload format (docs/push-notifications.md §2.4):
//
//	version (1 byte, 0x01) || type (1 byte) || body
const (
	envelopeVersion = 0x01
	// typeMessage: body = 16-byte message ID || the archive copy.
	typeMessage = 0x01
	// typeFetch: body = 16-byte conversation ID || 16-byte message ID (all
	// zeros when the message has no archive copy: fetch the latest).
	typeFetch = 0x02
)

// MaximumPayload is the largest payload the relay forwards (APNs and FCM
// allow 4 KiB of data, and base64 grows it by a third).
const MaximumPayload = 3072

// messageEnvelope carries the archive copy when it fits, and otherwise
// asks the device to fetch the message.
func messageEnvelope(conversationID uuid.UUID, messageID *uuid.UUID, archive []byte) []byte {
	if messageID != nil && len(archive) > 0 && 2+len(messageID)+len(archive) <= MaximumPayload {
		payload := append([]byte{envelopeVersion, typeMessage}, messageID[:]...)
		return append(payload, archive...)
	}
	payload := append([]byte{envelopeVersion, typeFetch}, conversationID[:]...)
	var target uuid.UUID
	if messageID != nil {
		target = *messageID
	}
	return append(payload, target[:]...)
}
