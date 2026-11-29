package push

import (
	"context"
	"encoding/base64"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aazam476/nexus-chat/apps/server/internal/delivery"
	"github.com/aazam476/nexus-chat/apps/server/internal/instanceconfig"
)

// conversation puts devices in a conversation and returns its ID.
func (f *fixture) conversation(devices ...Device) uuid.UUID {
	id := uuid.New()
	for _, device := range devices {
		f.members[id] = append(f.members[id], device.UserID)
	}
	return id
}

func message(conversationID uuid.UUID, sender Device) delivery.SentMessage {
	messageID := uuid.New()
	return delivery.SentMessage{ConversationID: conversationID, SenderID: sender.UserID, MessageID: &messageID, Archive: []byte("sealed")}
}

func TestMembersWhoAreAwayGetThePush(t *testing.T) {
	f := newFixture(t)
	alice := f.relayDevice(t, "alice", "h_alice")
	bob := f.relayDevice(t, "bob", "h_bob")
	carol := f.webPushDevice(t, "carol", "https://push.example/carol")
	dave := f.relayDevice(t, "dave", "h_dave")
	erin := f.device(t, "erin")
	f.presence[dave.UserID] = true
	sent := message(f.conversation(alice, bob, carol, dave, erin), alice)

	f.service.deliver(context.Background(), sent)

	require.Len(t, f.relay.batches, 1)
	assert.Equal(t, []string{"h_bob"}, handlesIn(f.relay.batches), "not the sender, not someone with the app open")
	push := f.relay.batches[0][0]
	assert.Equal(t, "high", push.Priority)
	assert.Equal(t, messageTTLSeconds, push.TTLSeconds)
	payload, err := base64.RawURLEncoding.DecodeString(push.Payload)
	require.NoError(t, err)
	assert.Equal(t, messageEnvelope(sent.ConversationID, sent.MessageID, sent.Archive), payload)
	require.Len(t, f.webPush.messages, 1)
	assert.Equal(t, "https://push.example/carol", f.webPush.messages[0].subscription.Endpoint)
	assert.Equal(t, "https://home.example", f.webPush.messages[0].subject)
	assert.Equal(t, payload, f.webPush.messages[0].payload)
}

func TestTheModeDecidesWhichWaysAreUsed(t *testing.T) {
	f := newFixture(t)
	alice := f.device(t, "alice")
	bob := f.relayDevice(t, "bob", "h_bob")
	carol := f.webPushDevice(t, "carol", "https://push.example/carol")
	conversation := f.conversation(alice, bob, carol)

	f.settings.mode = instanceconfig.PushSelfHosted
	f.service.deliver(context.Background(), message(conversation, alice))
	assert.Empty(t, f.relay.batches, "self-hosted never uses the relay")
	assert.Len(t, f.webPush.messages, 1)

	f.settings.mode = instanceconfig.PushOff
	f.service.deliver(context.Background(), message(conversation, alice))
	assert.Len(t, f.webPush.messages, 1, "off sends nothing")

	f.settings.mode, f.settings.domain = instanceconfig.PushOfficial, ""
	f.service.deliver(context.Background(), message(conversation, alice))
	assert.Empty(t, f.relay.batches, "no domain, no relay")
	assert.Len(t, f.webPush.messages, 2)
	assert.Equal(t, "mailto:admin@example.com", f.webPush.messages[1].subject)
}

func TestTheRelaysAnswersAreActedOn(t *testing.T) {
	f := newFixture(t)
	alice := f.device(t, "alice")
	gone := f.relayDevice(t, "gone", "h_gone")
	moved := f.relayDevice(t, "moved", "h_moved")
	busy := f.relayDevice(t, "busy", "h_busy")
	f.relay.answers["h_gone"] = relayResult{Error: "handle_unknown"}
	f.relay.answers["h_moved"] = relayResult{Error: "handle_wrong_instance"}
	f.relay.answers["h_busy"] = relayResult{Error: "rate_limited"}

	f.service.deliver(context.Background(), message(f.conversation(alice, gone, moved, busy), alice))

	assert.Equal(t, 1, f.registrations(t), "only the rate-limited device keeps its registration")
	assert.Empty(t, f.queuedDeletions(t), "the relay no longer knows the dropped handles")

	f.relay.answers["h_busy"] = relayResult{Error: "instance_blocked", Reason: "spam"}
	f.service.deliver(context.Background(), message(f.conversation(alice, busy), alice))
	status, err := f.service.Relay(context.Background())
	require.NoError(t, err)
	assert.Equal(t, RelayStatus{State: RelayBlocked, URL: "https://relay.example", Reason: "spam", CheckedAt: &now}, status)

	f.relay.sendErr = errors.New("relay down")
	f.service.deliver(context.Background(), message(f.conversation(alice, busy), alice))
	assert.Equal(t, 1, f.registrations(t), "a failed call drops nothing")
}

func TestAGoneSubscriptionIsDeleted(t *testing.T) {
	f := newFixture(t)
	alice := f.device(t, "alice")
	carol := f.webPushDevice(t, "carol", "https://push.example/carol")
	f.webPush.gone["https://push.example/carol"] = true

	f.service.deliver(context.Background(), message(f.conversation(alice, carol), alice))

	assert.Zero(t, f.registrations(t))
}

func TestBigBatchesAreSplit(t *testing.T) {
	f := newFixture(t)
	handles := make([]string, relayBatchSize+1)
	for index := range handles {
		handles[index] = "h_" + uuid.NewString()
	}

	f.service.sendRelay(context.Background(), handles, []byte{1})

	require.Len(t, f.relay.batches, 2)
	assert.Len(t, f.relay.batches[0], relayBatchSize)
	assert.Len(t, f.relay.batches[1], 1)
}

func TestNothingIsSentWhenLookupsFail(t *testing.T) {
	f := newFixture(t)
	alice := f.device(t, "alice")
	bob := f.relayDevice(t, "bob", "h_bob")

	f.service.deliver(context.Background(), message(uuid.New(), alice))
	f.settings.err = errors.New("database down")
	f.service.deliver(context.Background(), message(f.conversation(alice, bob), alice))
	f.settings.err = nil
	f.pool.Close()
	f.service.deliver(context.Background(), message(f.conversation(alice, bob), alice))

	assert.Empty(t, f.relay.batches)
}

func TestTheQueueIsWorkedUntilStopped(t *testing.T) {
	f := newFixture(t)
	alice := f.device(t, "alice")
	bob := f.relayDevice(t, "bob", "h_bob")
	conversation := f.conversation(alice, bob)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { f.service.Run(ctx); close(done) }()

	f.service.MessageSent(ctx, message(conversation, alice))
	require.Eventually(t, func() bool {
		f.relay.mutex.Lock()
		defer f.relay.mutex.Unlock()
		return len(f.relay.batches) == 1
	}, 5*time.Second, 10*time.Millisecond)
	cancel()
	<-done
	assert.Equal(t, []string{"home.example"}, f.relay.registered, "Run registers with the relay first")

	for range queueSize + 1 {
		f.service.MessageSent(context.Background(), message(conversation, alice))
	}
	assert.Len(t, f.service.queue, queueSize, "a full queue drops instead of blocking")
}
