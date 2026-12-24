package voice

import (
	"context"

	"github.com/google/uuid"
)

// Rebalance moves every mesh call that no longer fits the instance's
// voice policy to LiveKit, as after the admin changes the mode or lowers
// the P2P cap. Calls already on LiveKit stay there, as they do when
// people leave (ADR 0009).
func (service *Service) Rebalance(ctx context.Context) error {
	policy, err := service.policy(ctx)
	if err != nil {
		return err
	}
	for _, snapshot := range service.moveMeshes(policy) {
		service.dependencies.Notifier.VoiceTransportChanged(ctx, participantIDs(snapshot), snapshot.Room, TransportSFU)
		service.announce(ctx, snapshot)
	}
	return nil
}

// moveMeshes switches the mesh rooms that policy sends to LiveKit, under
// the lock, and returns them as they are now.
func (service *Service) moveMeshes(policy Policy) []Snapshot {
	all := service.rooms
	all.mutex.Lock()
	defer all.mutex.Unlock()
	var moved []Snapshot
	for id, room := range all.byID {
		if room.transport != TransportP2P || decide(policy, all.shapeLocked(id, uuid.Nil, nil)) != TransportSFU {
			continue
		}
		room.transport = TransportSFU
		moved = append(moved, all.snapshotLocked(id))
	}
	return moved
}
