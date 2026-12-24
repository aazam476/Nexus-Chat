package realtime

import (
	"context"
	"encoding/json"
	"log/slog"
	"time"

	"github.com/google/uuid"

	"github.com/aazam476/nexus-chat/apps/server/internal/voice"
)

// Voice over the gateway (docs/realtime-protocol.md §4–5): devices relay
// P2P signalling to each other with voice_signal frames, and hear about
// rooms through voice_state, voice_transport, voice_signal and voice_moved.

const typeVoiceSignal = "voice_signal"

// Voice events.
const (
	// TypeVoiceState: who is in a voice channel or call changed.
	TypeVoiceState = "voice_state"
	// TypeVoiceTransport: the room moved to another transport; devices ask
	// for fresh credentials with POST /api/v1/voice/rejoin.
	TypeVoiceTransport = "voice_transport"
	// TypeVoiceSignal: P2P signalling from another participant.
	TypeVoiceSignal = "voice_signal"
	// TypeVoiceMoved: a moderator moved the user to another voice channel.
	TypeVoiceMoved = "voice_moved"
)

// VoiceRelay is the voice service as the gateway uses it.
type VoiceRelay interface {
	Relay(ctx context.Context, from uuid.UUID, to uuid.UUID, signal voice.Signal) error
}

// Departures hears about users whose last device went away for good.
type Departures interface {
	Disconnected(ctx context.Context, userID uuid.UUID)
}

type voiceSignalFrame struct {
	Room string          `json:"room"`
	To   string          `json:"to"`
	Data json.RawMessage `json:"data"`
}

// VoiceParticipantData matches the API's VoiceParticipant.
type VoiceParticipantData struct {
	UserID     uuid.UUID `json:"userId"`
	SelfMute   bool      `json:"selfMute"`
	SelfDeaf   bool      `json:"selfDeaf"`
	ServerMute bool      `json:"serverMute"`
	ServerDeaf bool      `json:"serverDeaf"`
	Video      bool      `json:"video"`
	Screen     bool      `json:"screen"`
	JoinedAt   time.Time `json:"joinedAt"`
}

// VoiceRoomData matches the API's VoiceRoom.
type VoiceRoomData struct {
	Room         string                 `json:"room"`
	ServerID     *uuid.UUID             `json:"serverId,omitempty"`
	Transport    string                 `json:"transport,omitempty"`
	Participants []VoiceParticipantData `json:"participants"`
}

type voiceTransportData struct {
	Room      string `json:"room"`
	Transport string `json:"transport"`
}

type voiceSignalData struct {
	Room string          `json:"room"`
	From uuid.UUID       `json:"from"`
	Data json.RawMessage `json:"data"`
}

type voiceMovedData struct {
	Room string `json:"room"`
}

// VoiceStateChanged sends a room's state to everyone who can see it (it
// implements voice.Notifier).
func (hub *Hub) VoiceStateChanged(_ context.Context, audience []uuid.UUID, room voice.Snapshot) {
	data := VoiceRoomData{Room: room.Room.String(), ServerID: room.ServerID, Transport: room.Transport, Participants: []VoiceParticipantData{}}
	for _, state := range room.Participants {
		data.Participants = append(data.Participants, VoiceParticipantData{
			UserID: state.UserID, SelfMute: state.SelfMute, SelfDeaf: state.SelfDeaf,
			ServerMute: state.ServerMute, ServerDeaf: state.ServerDeaf,
			Video: state.Video, Screen: state.Screen, JoinedAt: state.JoinedAt,
		})
	}
	hub.SendToUsers(audience, TypeVoiceState, data)
}

// VoiceTransportChanged tells participants to move transports.
func (hub *Hub) VoiceTransportChanged(_ context.Context, participants []uuid.UUID, room voice.RoomID, transport string) {
	hub.SendToUsers(participants, TypeVoiceTransport, voiceTransportData{Room: room.String(), Transport: transport})
}

// VoiceSignal relays signalling to one participant.
func (hub *Hub) VoiceSignal(_ context.Context, to uuid.UUID, signal voice.Signal) {
	hub.SendToUsers([]uuid.UUID{to}, TypeVoiceSignal, voiceSignalData{Room: signal.Room.String(), From: signal.From, Data: signal.Data})
}

// VoiceMoved tells a user's devices to join another room.
func (hub *Hub) VoiceMoved(_ context.Context, userID uuid.UUID, room voice.RoomID) {
	hub.SendToUsers([]uuid.UUID{userID}, TypeVoiceMoved, voiceMovedData{Room: room.String()})
}

// voiceSignal handles a voice_signal frame. Refusals answer with an error
// frame; the connection stays open.
func (connection *connection) voiceSignal(ctx context.Context, session *gatewaySession, frame clientFrame) *closeReason {
	var data voiceSignalFrame
	if err := decodeData(frame, &data); err != nil {
		return &closeReason{closeMalformed, "malformed voice_signal"}
	}
	room, ok := voice.ParseRoomID(data.Room)
	to, err := uuid.Parse(data.To)
	if !ok || err != nil {
		connection.send(ctx, serverFrame{Type: typeError, ID: frame.ID, Data: errorData{Code: "invalid_signal", Message: "room and to must name a room and a user"}})
		return nil
	}
	err = connection.gateway.options.Voice.Relay(ctx, session.userID, to, voice.Signal{Room: room, Data: data.Data})
	if err != nil {
		connection.logger().DebugContext(ctx, "voice signal refused", slog.Any("error", err))
		connection.send(ctx, serverFrame{Type: typeError, ID: frame.ID, Data: errorData{Code: "not_in_call", Message: "you and they are not in the same P2P call"}})
	}
	return nil
}
