package realtime

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aazam476/nexus-chat/apps/server/internal/accounts/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/voice"
)

// fakeVoice records relayed signals and departures, refusing when told to.
type fakeVoice struct {
	mutex    sync.Mutex
	signals  []voice.Signal
	targets  []uuid.UUID
	departed []uuid.UUID
	refuse   bool
}

func (fake *fakeVoice) Relay(_ context.Context, from uuid.UUID, to uuid.UUID, signal voice.Signal) error {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	if fake.refuse {
		return voice.ErrNotInRoom
	}
	signal.From = from
	fake.signals = append(fake.signals, signal)
	fake.targets = append(fake.targets, to)
	return nil
}

func (fake *fakeVoice) Disconnected(_ context.Context, userID uuid.UUID) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	fake.departed = append(fake.departed, userID)
}

func withVoice(t *testing.T, fixture gatewayFixture, relay VoiceRelay) gatewayFixture {
	t.Helper()
	gateway := NewGateway(GatewayOptions{
		Hub: fixture.hub, Sessions: fixture.accounts, Users: fixture.accounts, Logger: slog.New(slog.DiscardHandler),
		Voice: relay, HeartbeatInterval: time.Second, IdentifyTimeout: time.Second,
	})
	server := httptest.NewServer(gateway)
	t.Cleanup(server.Close)
	fixture.server, fixture.gateway = server, gateway
	return fixture
}

func TestVoiceSignalFramesAreRelayed(t *testing.T) {
	relay := &fakeVoice{}
	fixture := withVoice(t, newGatewayFixture(t, time.Second), relay)
	phone := fixture.dial(t)
	phone.identify(aliceToken)
	room := voice.RoomID{Kind: voice.KindChannel, ID: uuid.New()}
	to := uuid.New()

	phone.send(`{"type":"voice_signal","data":{"room":"` + room.String() + `","to":"` + to.String() + `","data":{"sdp":"offer"}}}`)
	phone.send(`{"type":"voice_signal","id":"bad","data":{"room":"lounge","to":"` + to.String() + `","data":{}}}`)
	refusal := phone.receiveType(typeError)

	assert.Contains(t, string(refusal.Data), "invalid_signal")
	relay.mutex.Lock()
	assert.Equal(t, []voice.Signal{{Room: room, From: fixture.user.ID, Data: json.RawMessage(`{"sdp":"offer"}`)}}, relay.signals)
	assert.Equal(t, []uuid.UUID{to}, relay.targets)
	relay.refuse = true
	relay.mutex.Unlock()
	phone.send(`{"type":"voice_signal","id":"r","data":{"room":"` + room.String() + `","to":"` + to.String() + `","data":{}}}`)
	assert.Contains(t, string(phone.receiveType(typeError).Data), "not_in_call")
	phone.send(`{"type":"voice_signal","data":"nope"}`)
	assert.Equal(t, websocket.StatusCode(closeMalformed), phone.closedWith())
}

func TestVoiceSignalWithoutVoiceIsUnknown(t *testing.T) {
	fixture := newGatewayFixture(t, time.Second)
	phone := fixture.dial(t)
	phone.identify(aliceToken)

	phone.send(`{"type":"voice_signal","id":"v","data":{}}`)

	assert.Contains(t, string(phone.receiveType(typeError).Data), "unknown_type")
}

func TestVoiceEventsReachDevices(t *testing.T) {
	hub := NewHub(&testClock{now: testNow})
	user := store.User{ID: uuid.New(), Status: "online"}
	outbox := make(chan []byte, outboxSize)
	hub.connect(user, link{outbox: outbox, kick: func() {}})
	drain(outbox)
	room := voice.RoomID{Kind: voice.KindChannel, ID: uuid.New()}
	server := uuid.New()

	hub.VoiceStateChanged(t.Context(), []uuid.UUID{user.ID}, voice.Snapshot{
		Room: room, ServerID: &server, Transport: voice.TransportP2P,
		Participants: []voice.State{{UserID: user.ID, SelfMute: true, JoinedAt: testNow}},
	})
	hub.VoiceStateChanged(t.Context(), []uuid.UUID{user.ID}, voice.Snapshot{Room: room})
	hub.VoiceTransportChanged(t.Context(), []uuid.UUID{user.ID}, room, voice.TransportSFU)
	hub.VoiceSignal(t.Context(), user.ID, voice.Signal{Room: room, From: server, Data: json.RawMessage(`{"ice":1}`)})
	hub.VoiceMoved(t.Context(), user.ID, room)

	frames := drain(outbox)
	require.Len(t, frames, 5)
	assert.Contains(t, frames[0], `"type":"voice_state"`)
	assert.Contains(t, frames[0], `"selfMute":true`)
	assert.Contains(t, frames[0], `"transport":"p2p"`)
	assert.Contains(t, frames[1], `"participants":[]`)
	assert.NotContains(t, frames[1], `"transport"`)
	assert.Contains(t, frames[2], `"type":"voice_transport"`)
	assert.Contains(t, frames[2], `"transport":"sfu"`)
	assert.Contains(t, frames[3], `"type":"voice_signal"`)
	assert.Contains(t, frames[3], `"data":{"ice":1}`)
	assert.Contains(t, frames[4], `"type":"voice_moved"`)
	assert.Contains(t, frames[4], `"room":"`+room.String()+`"`)
}

func TestSweepTakesDepartedUsersOutOfCalls(t *testing.T) {
	clock := &testClock{now: testNow}
	hub := NewHub(clock)
	user := store.User{ID: uuid.New(), Status: "online"}
	outbox := make(chan []byte, outboxSize)
	session := hub.connect(user, link{outbox: outbox, kick: func() {}})
	hub.disconnect(session, outbox)
	departures := &fakeVoice{}
	sweeper := NewSweeper(hub, &fakeStatuses{}, departures, slog.New(slog.DiscardHandler))

	sweeper.Sweep(t.Context())
	assert.Empty(t, departures.departed, "still within the resume window")
	clock.advance(resumeWindow + time.Second)
	sweeper.Sweep(t.Context())

	assert.Equal(t, []uuid.UUID{user.ID}, departures.departed)
}
