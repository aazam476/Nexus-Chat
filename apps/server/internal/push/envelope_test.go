package push

import (
	"bytes"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestTheArchiveCopyTravelsWhenItFits(t *testing.T) {
	conversationID, messageID := uuid.New(), uuid.New()
	archive := bytes.Repeat([]byte{7}, MaximumPayload-18)

	payload := messageEnvelope(conversationID, &messageID, archive)

	assert.Len(t, payload, MaximumPayload)
	assert.Equal(t, []byte{envelopeVersion, typeMessage}, payload[:2])
	assert.Equal(t, messageID[:], payload[2:18])
	assert.Equal(t, archive, payload[18:])
}

func TestOtherwiseTheDeviceIsToldWhatToFetch(t *testing.T) {
	conversationID, messageID := uuid.New(), uuid.New()

	tooBig := messageEnvelope(conversationID, &messageID, bytes.Repeat([]byte{7}, MaximumPayload-17))
	noArchive := messageEnvelope(conversationID, nil, nil)

	assert.Equal(t, append(append([]byte{envelopeVersion, typeFetch}, conversationID[:]...), messageID[:]...), tooBig)
	assert.Equal(t, append(append([]byte{envelopeVersion, typeFetch}, conversationID[:]...), make([]byte, 16)...), noArchive,
		"no message ID: fetch the latest")
}
