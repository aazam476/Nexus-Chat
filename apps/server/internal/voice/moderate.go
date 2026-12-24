package voice

import (
	"context"

	"github.com/google/uuid"
)

// Moderation is what a moderator changes about someone in a voice channel.
// Nil fields stay as they are.
type Moderation struct {
	ServerMute *bool
	ServerDeaf *bool
	// MoveTo is another voice channel in the same server.
	MoveTo *uuid.UUID
}

// transfer is one move between voice channels.
type transfer struct {
	target uuid.UUID
	to     RoomID
	from   RoomID
}

// Moderate server-mutes, server-deafens or moves the target, who must be
// in a voice channel. Each change needs its permission in that channel.
func (service *Service) Moderate(ctx context.Context, moderatorID uuid.UUID, targetID uuid.UUID, change Moderation) (Snapshot, error) {
	room, found := service.rooms.whereIs(targetID)
	if !found || room.Kind != KindChannel {
		return Snapshot{}, ErrNotInRoom
	}
	grant, err := service.dependencies.Channels.VoiceChannel(ctx, room.ID, moderatorID)
	if err != nil {
		return Snapshot{}, err
	}
	if !mayChange(grant, change) {
		return Snapshot{}, ErrForbidden
	}
	if change.MoveTo != nil {
		target := transfer{target: targetID, to: RoomID{Kind: KindChannel, ID: *change.MoveTo}, from: room}
		if err := service.move(ctx, moderatorID, grant, target); err != nil {
			return Snapshot{}, err
		}
	}
	snapshot, err := service.setServerFlags(room, targetID, change)
	if err != nil {
		return Snapshot{}, err
	}
	service.announce(ctx, snapshot)
	return snapshot, nil
}

// setServerFlags records a server mute or deafen. A deafened participant is
// also muted, as when they deafen themselves.
func (service *Service) setServerFlags(room RoomID, targetID uuid.UUID, change Moderation) (Snapshot, error) {
	all := service.rooms
	all.mutex.Lock()
	defer all.mutex.Unlock()
	if change.MoveTo != nil {
		return all.snapshotLocked(room), nil
	}
	current := all.byID[room]
	if current == nil || current.participants[targetID] == nil {
		return Snapshot{}, ErrNotInRoom
	}
	state := current.participants[targetID]
	state.ServerDeaf = valueOr(change.ServerDeaf, state.ServerDeaf)
	state.ServerMute = valueOr(change.ServerMute, state.ServerMute) || state.ServerDeaf
	return all.snapshotLocked(room), nil
}

// move checks a moderator may move the target between two channels of one
// server, then takes the target out and tells their device to join the
// other channel. The device joins itself, so it gets its own credentials.
func (service *Service) move(ctx context.Context, moderatorID uuid.UUID, from ChannelGrant, change transfer) error {
	if !from.Move {
		return ErrForbidden
	}
	to, err := service.dependencies.Channels.VoiceChannel(ctx, change.to.ID, moderatorID)
	if err != nil {
		return err
	}
	if !to.Move || to.ServerID != from.ServerID {
		return ErrForbidden
	}
	theirs, err := service.dependencies.Channels.VoiceChannel(ctx, change.to.ID, change.target)
	if err != nil || !theirs.Connect {
		return ErrForbidden
	}
	service.Leave(ctx, change.target)
	service.dependencies.Notifier.VoiceMoved(ctx, change.target, change.to)
	return nil
}

// mayChange reports whether the moderator's grant covers a mute or deafen.
func mayChange(grant ChannelGrant, change Moderation) bool {
	return (change.ServerMute == nil || grant.Mute) && (change.ServerDeaf == nil || grant.Deafen)
}

func valueOr(value *bool, fallback bool) bool {
	if value == nil {
		return fallback
	}
	return *value
}

// Relay forwards P2P signalling from one participant to another in the
// same mesh. Anything else is dropped with an error.
func (service *Service) Relay(ctx context.Context, from uuid.UUID, to uuid.UUID, signal Signal) error {
	if from == to || len(signal.Data) == 0 || len(signal.Data) > maximumSignal {
		return ErrForbidden
	}
	service.rooms.mutex.Lock()
	room, fromIn := service.rooms.byUser[from]
	toRoom, toIn := service.rooms.byUser[to]
	mesh := fromIn && service.rooms.byID[room].transport == TransportP2P
	service.rooms.mutex.Unlock()
	if !mesh || !toIn || room != toRoom || room != signal.Room {
		return ErrNotInRoom
	}
	signal.From = from
	service.dependencies.Notifier.VoiceSignal(ctx, to, signal)
	return nil
}

// Disconnected takes a user whose last device went away out of their room.
func (service *Service) Disconnected(ctx context.Context, userID uuid.UUID) {
	service.Leave(ctx, userID)
}
