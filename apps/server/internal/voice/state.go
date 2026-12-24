package voice

import (
	"context"

	"github.com/google/uuid"
)

// SelfState is what a participant sets about themselves.
type SelfState struct {
	Mute   bool
	Deaf   bool
	Video  bool
	Screen bool
}

// SetSelf changes the user's own mute, deafen, video and screen state.
// Turning on video or a screen may move an Auto room to LiveKit.
func (service *Service) SetSelf(ctx context.Context, userID uuid.UUID, self SelfState) (Snapshot, error) {
	room, found := service.rooms.whereIs(userID)
	if !found {
		return Snapshot{}, ErrNotInRoom
	}
	grant, _, err := service.grantIn(ctx, room, userID)
	if err != nil {
		return Snapshot{}, err
	}
	if (self.Video && !grant.Video) || (self.Screen && !grant.Screen) {
		return Snapshot{}, ErrForbidden
	}
	policy, err := service.policy(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	snapshot, switched, err := service.apply(room, userID, self, policy)
	if err != nil {
		return Snapshot{}, err
	}
	if switched {
		service.dependencies.Notifier.VoiceTransportChanged(ctx, participantIDs(snapshot), room, TransportSFU)
	}
	service.announce(ctx, snapshot)
	return snapshot, nil
}

// apply changes the participant's state under the lock and moves the room
// to LiveKit when the change no longer fits a mesh. A P2P-only room keeps
// its mesh: "" from decide only refuses joins.
func (service *Service) apply(room RoomID, userID uuid.UUID, self SelfState, policy Policy) (Snapshot, bool, error) {
	all := service.rooms
	all.mutex.Lock()
	defer all.mutex.Unlock()
	current := all.byID[room]
	if current == nil || current.participants[userID] == nil || all.byUser[userID] != room {
		return Snapshot{}, false, ErrNotInRoom
	}
	changed := *current.participants[userID]
	changed.SelfDeaf = self.Deaf
	changed.SelfMute = self.Mute || self.Deaf
	changed.Video = self.Video
	changed.Screen = self.Screen
	transport := decide(policy, all.shapeLocked(room, uuid.Nil, &changed))
	switched := false
	if transport != "" && transport != current.transport {
		switched = current.transport == TransportP2P
		current.transport = transport
	}
	*current.participants[userID] = changed
	return all.snapshotLocked(room), switched, nil
}
