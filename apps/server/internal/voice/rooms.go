package voice

import (
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// Kinds of room.
const (
	// KindChannel is a server voice channel.
	KindChannel = "channel"
	// KindConversation is a call in a DM or group DM.
	KindConversation = "conversation"
)

// RoomID names a room: its kind and the channel's or conversation's ID.
type RoomID struct {
	Kind string
	ID   uuid.UUID
}

// String is the room's name in the API, in LiveKit and in signalling,
// for example "channel:0195…".
func (room RoomID) String() string {
	return room.Kind + ":" + room.ID.String()
}

// ParseRoomID reads a room's name; ok is false for anything else.
func ParseRoomID(text string) (RoomID, bool) {
	kind, rest, found := strings.Cut(text, ":")
	id, err := uuid.Parse(rest)
	if !found || err != nil || (kind != KindChannel && kind != KindConversation) {
		return RoomID{}, false
	}
	return RoomID{Kind: kind, ID: id}, true
}

// State is one participant as everyone in the room sees them.
type State struct {
	UserID     uuid.UUID
	SelfMute   bool
	SelfDeaf   bool
	ServerMute bool
	ServerDeaf bool
	Video      bool
	Screen     bool
	JoinedAt   time.Time
	// LiveKitOnly is set when the participant's device cannot join a mesh.
	LiveKitOnly bool
}

// sending reports whether the participant sends video or a screen.
func (state State) sending() bool {
	return state.Video || state.Screen
}

// Snapshot is a room as it is now.
type Snapshot struct {
	Room      RoomID
	ServerID  *uuid.UUID
	Transport string
	// Participants are ordered by when they joined.
	Participants []State
}

type liveRoom struct {
	serverID     *uuid.UUID
	transport    string
	participants map[uuid.UUID]*State
}

// rooms holds every active room in memory. Calls are live state: after a
// restart, apps rejoin, so nothing is stored.
type rooms struct {
	mutex  sync.Mutex
	byID   map[RoomID]*liveRoom
	byUser map[uuid.UUID]RoomID
}

func newRooms() *rooms {
	return &rooms{byID: map[RoomID]*liveRoom{}, byUser: map[uuid.UUID]RoomID{}}
}

// snapshotLocked copies a room; the caller holds the mutex.
func (all *rooms) snapshotLocked(id RoomID) Snapshot {
	found, exists := all.byID[id]
	if !exists {
		return Snapshot{Room: id}
	}
	participants := make([]State, 0, len(found.participants))
	for _, state := range found.participants {
		participants = append(participants, *state)
	}
	slices.SortFunc(participants, func(first, second State) int {
		if order := first.JoinedAt.Compare(second.JoinedAt); order != 0 {
			return order
		}
		return strings.Compare(first.UserID.String(), second.UserID.String())
	})
	return Snapshot{Room: id, ServerID: found.serverID, Transport: found.transport, Participants: participants}
}

// snapshot copies a room.
func (all *rooms) snapshot(id RoomID) Snapshot {
	all.mutex.Lock()
	defer all.mutex.Unlock()
	return all.snapshotLocked(id)
}

// whereIs returns the room the user is in, if any.
func (all *rooms) whereIs(userID uuid.UUID) (RoomID, bool) {
	all.mutex.Lock()
	defer all.mutex.Unlock()
	id, found := all.byUser[userID]
	return id, found
}

// shapeLocked is the room's shape if joiner (who may be uuid.Nil) joined
// and change applied to the participant changing; the caller holds the mutex.
func (all *rooms) shapeLocked(id RoomID, joiner uuid.UUID, changing *State) roomShape {
	found := all.byID[id]
	shape := roomShape{}
	if found == nil {
		found = &liveRoom{participants: map[uuid.UUID]*State{}}
	}
	shape.current = found.transport
	people := maps.Clone(found.participants)
	if joiner != uuid.Nil {
		people[joiner] = &State{UserID: joiner}
	}
	if changing != nil {
		people[changing.UserID] = changing
	}
	shape.people = len(people)
	for _, state := range people {
		if state.sending() {
			shape.senders++
		}
		shape.liveKitOnly = shape.liveKitOnly || state.LiveKitOnly
	}
	return shape
}

// leaveLocked removes the user from their room and returns the room as it
// is afterwards; the room goes away with its last participant, but the
// snapshot keeps its server so the change can still be announced. The
// caller holds the mutex.
func (all *rooms) leaveLocked(userID uuid.UUID) (Snapshot, bool) {
	id, found := all.byUser[userID]
	if !found {
		return Snapshot{}, false
	}
	delete(all.byUser, userID)
	current := all.byID[id]
	delete(current.participants, userID)
	snapshot := all.snapshotLocked(id)
	if len(current.participants) == 0 {
		delete(all.byID, id)
		snapshot.Transport = ""
	}
	return snapshot, true
}

// inServer returns the server's voice channel rooms.
func (all *rooms) inServer(serverID uuid.UUID) []Snapshot {
	all.mutex.Lock()
	defer all.mutex.Unlock()
	var snapshots []Snapshot
	for id, found := range all.byID {
		if found.serverID != nil && *found.serverID == serverID {
			snapshots = append(snapshots, all.snapshotLocked(id))
		}
	}
	slices.SortFunc(snapshots, func(first, second Snapshot) int { return strings.Compare(first.Room.String(), second.Room.String()) })
	return snapshots
}
