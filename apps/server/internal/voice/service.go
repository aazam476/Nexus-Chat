package voice

import (
	"context"
	"encoding/json"
	"errors"

	"github.com/google/uuid"

	"github.com/aazam476/nexus-chat/apps/server/internal/platform/clock"
)

// Errors the service returns.
var (
	// ErrNotFound means the room does not exist or the user may not see it.
	ErrNotFound = errors.New("voice: room not found")
	// ErrForbidden means the user lacks the permission for the action.
	ErrForbidden = errors.New("voice: not allowed")
	// ErrFull means a P2P-only room is at the admin's cap.
	ErrFull = errors.New("voice: room is full")
	// ErrDirectOnly means the instance only allows P2P calls, which the
	// joining device cannot take part in.
	ErrDirectOnly = errors.New("voice: calls are direct only")
	// ErrNotInRoom means the user (or the target) is not in a room.
	ErrNotInRoom = errors.New("voice: not in a room")
)

// ChannelGrant is what a user may do in one voice channel, with its server.
type ChannelGrant struct {
	ServerID uuid.UUID
	Connect  bool
	Speak    bool
	Video    bool
	Screen   bool
	Mute     bool
	Deafen   bool
	Move     bool
}

// ChannelAccess answers who may do what in voice channels (the servers
// package).
type ChannelAccess interface {
	// VoiceChannel returns the user's grant in a voice channel, or
	// ErrNotFound when it is not a voice channel the user can see.
	VoiceChannel(ctx context.Context, channelID uuid.UUID, userID uuid.UUID) (ChannelGrant, error)
	// ServerMemberIDs lists the server's members.
	ServerMemberIDs(ctx context.Context, serverID uuid.UUID) ([]uuid.UUID, error)
}

// Conversations answers who is in a DM or group DM.
type Conversations interface {
	// MemberIDs lists the conversation's members; ErrNotFound-like errors
	// come back when the conversation does not exist.
	MemberIDs(ctx context.Context, conversationID uuid.UUID) ([]uuid.UUID, error)
}

// Notifier tells devices about rooms over the gateway.
type Notifier interface {
	// VoiceStateChanged sends a room's new state to everyone who can see it.
	VoiceStateChanged(ctx context.Context, audience []uuid.UUID, room Snapshot)
	// VoiceTransportChanged tells a room's participants to move transports.
	VoiceTransportChanged(ctx context.Context, participants []uuid.UUID, room RoomID, transport string)
	// VoiceSignal relays P2P signalling to one participant.
	VoiceSignal(ctx context.Context, to uuid.UUID, signal Signal)
	// VoiceMoved tells a user a moderator moved them to another room.
	VoiceMoved(ctx context.Context, userID uuid.UUID, room RoomID)
}

// Settings reads the admin's voice policy.
type Settings interface {
	VoiceSettings(ctx context.Context) (mode string, cap int, err error)
}

// TURNHealth reports whether coturn is reachable.
type TURNHealth interface {
	TURNHealthy(ctx context.Context) bool
}

// Dependencies are what the service needs.
type Dependencies struct {
	Channels      ChannelAccess
	Conversations Conversations
	Notifier      Notifier
	Settings      Settings
	TURN          TURNHealth
	Secrets       MediaSecrets
	Clock         clock.Clock
}

// Signal is one P2P signalling message (an SDP offer or answer, or an ICE
// candidate). The server relays Data without reading it.
type Signal struct {
	Room RoomID
	From uuid.UUID
	Data json.RawMessage
}

// maximumSignal bounds a relayed signalling message; the gateway's frame
// limit is the same, so an SDP offer with every codec still fits.
const maximumSignal = 16 << 10

// Service runs voice rooms.
type Service struct {
	dependencies Dependencies
	rooms        *rooms
}

// NewService returns a service with no rooms.
func NewService(dependencies Dependencies) *Service {
	return &Service{dependencies: dependencies, rooms: newRooms()}
}

// policy reads the admin's settings and coturn's health. With SFU mode
// coturn is not needed, so it is not probed.
func (service *Service) policy(ctx context.Context) (Policy, error) {
	mode, limit, err := service.dependencies.Settings.VoiceSettings(ctx)
	if err != nil {
		return Policy{}, err
	}
	healthy := mode == ModeSFU || service.dependencies.TURN.TURNHealthy(ctx)
	return Policy{Mode: mode, Cap: limit, TURNHealthy: healthy}, nil
}

// audience is everyone who may see a room: the server's members for a
// voice channel, the conversation's members for a call.
func (service *Service) audience(ctx context.Context, snapshot Snapshot) ([]uuid.UUID, error) {
	if snapshot.ServerID != nil {
		return service.dependencies.Channels.ServerMemberIDs(ctx, *snapshot.ServerID)
	}
	return service.dependencies.Conversations.MemberIDs(ctx, snapshot.Room.ID)
}

// announce sends a room's state to its audience. A failure to list the
// audience only costs a live update; apps also read rooms on reconnect.
func (service *Service) announce(ctx context.Context, snapshot Snapshot) {
	audience, err := service.audience(ctx, snapshot)
	if err != nil {
		return
	}
	service.dependencies.Notifier.VoiceStateChanged(ctx, audience, snapshot)
}

// participantIDs lists who is in a room.
func participantIDs(snapshot Snapshot) []uuid.UUID {
	ids := make([]uuid.UUID, 0, len(snapshot.Participants))
	for _, state := range snapshot.Participants {
		ids = append(ids, state.UserID)
	}
	return ids
}
