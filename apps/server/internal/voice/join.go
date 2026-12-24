package voice

import (
	"context"
	"slices"

	"github.com/google/uuid"
)

// Session is what a device needs to take part in a room.
type Session struct {
	Snapshot Snapshot
	// LiveKitToken is set when the room is on LiveKit.
	LiveKitToken string
	// TURN is set when the room is a P2P mesh.
	TURN *TURNCredential
	// May is what the user may do in the room.
	May ChannelGrant
}

// conversationGrant is what everyone in a DM or group DM call may do.
func conversationGrant() ChannelGrant {
	return ChannelGrant{Connect: true, Speak: true, Video: true, Screen: true}
}

// grantIn returns what the user may do in a room.
func (service *Service) grantIn(ctx context.Context, room RoomID, userID uuid.UUID) (ChannelGrant, *uuid.UUID, error) {
	if room.Kind == KindChannel {
		grant, err := service.dependencies.Channels.VoiceChannel(ctx, room.ID, userID)
		if err != nil {
			return ChannelGrant{}, nil, err
		}
		serverID := grant.ServerID
		return grant, &serverID, nil
	}
	members, err := service.dependencies.Conversations.MemberIDs(ctx, room.ID)
	if err != nil || !slices.Contains(members, userID) {
		return ChannelGrant{}, nil, ErrNotFound
	}
	return conversationGrant(), nil, nil
}

// Device is what the joining device can do.
type Device struct {
	// LiveKitOnly is set by devices that cannot take part in a P2P mesh: the
	// phone apps, until their frame encryption is shown to interoperate with
	// the browser's (e2ee-design.md §9). A room with one moves to LiveKit.
	LiveKitOnly bool
}

// joining is one join in progress.
type joining struct {
	room     RoomID
	userID   uuid.UUID
	serverID *uuid.UUID
	policy   Policy
	device   Device
}

// Join puts the user in a room from a device that can do both transports.
func (service *Service) Join(ctx context.Context, room RoomID, userID uuid.UUID) (Session, error) {
	return service.JoinFrom(ctx, room, userID, Device{})
}

// JoinFrom puts the user in a room, leaving any other room first, and
// returns what their device needs. Joining the room the user is already in
// returns a fresh session without changing anything.
func (service *Service) JoinFrom(ctx context.Context, room RoomID, userID uuid.UUID, device Device) (Session, error) {
	grant, serverID, err := service.grantIn(ctx, room, userID)
	if err != nil {
		return Session{}, err
	}
	if !grant.Connect {
		return Session{}, ErrForbidden
	}
	policy, err := service.policy(ctx)
	if err != nil {
		return Session{}, err
	}
	if device.LiveKitOnly && policy.Mode == ModeP2P {
		return Session{}, ErrDirectOnly
	}
	left, switched, err := service.enter(joining{room: room, userID: userID, serverID: serverID, policy: policy, device: device})
	if err != nil {
		return Session{}, err
	}
	if left != nil {
		service.announce(ctx, *left)
	}
	snapshot := service.rooms.snapshot(room)
	if switched {
		service.dependencies.Notifier.VoiceTransportChanged(ctx, participantIDs(snapshot), room, TransportSFU)
	}
	service.announce(ctx, snapshot)
	return service.session(snapshot, userID, grant)
}

// enter adds the user to the room under the lock. It returns the room the
// user left, if any, and whether the room moved from a mesh to LiveKit.
func (service *Service) enter(join joining) (*Snapshot, bool, error) {
	all := service.rooms
	all.mutex.Lock()
	defer all.mutex.Unlock()
	if current, found := all.byUser[join.userID]; found && current == join.room {
		return nil, false, nil
	}
	joiner := &State{UserID: join.userID, LiveKitOnly: join.device.LiveKitOnly}
	transport := decide(join.policy, all.shapeLocked(join.room, uuid.Nil, joiner))
	if transport == "" {
		return nil, false, ErrFull
	}
	var left *Snapshot
	if previous, found := all.leaveLocked(join.userID); found {
		left = &previous
	}
	target := all.byID[join.room]
	if target == nil {
		target = &liveRoom{serverID: join.serverID, participants: map[uuid.UUID]*State{}}
		all.byID[join.room] = target
	}
	switched := target.transport == TransportP2P && transport == TransportSFU
	target.transport = transport
	joiner.JoinedAt = service.dependencies.Clock.Now()
	target.participants[join.userID] = joiner
	all.byUser[join.userID] = join.room
	return left, switched, nil
}

// session builds the credentials for the room's transport.
func (service *Service) session(snapshot Snapshot, userID uuid.UUID, grant ChannelGrant) (Session, error) {
	session := Session{Snapshot: snapshot, May: grant}
	now := service.dependencies.Clock.Now()
	if snapshot.Transport == TransportP2P {
		credential := turnCredential(service.dependencies.Secrets.TURNSecret, userID, now)
		session.TURN = &credential
		return session, nil
	}
	var state State
	for _, participant := range snapshot.Participants {
		if participant.UserID == userID {
			state = participant
		}
	}
	token, err := LiveKitToken(service.dependencies.Secrets, Grants{
		Room: snapshot.Room.String(), Identity: userID, Publish: sources(grant, state),
	}, now)
	if err != nil {
		return Session{}, err
	}
	session.LiveKitToken = token
	return session, nil
}

// sources lists what the user may send on LiveKit. A server mute takes the
// microphone away in the token itself, so a modified app cannot ignore it
// after reconnecting.
func sources(grant ChannelGrant, state State) []string {
	var publish []string
	if grant.Speak && !state.ServerMute {
		publish = append(publish, "microphone")
	}
	if grant.Video {
		publish = append(publish, "camera")
	}
	if grant.Screen {
		publish = append(publish, "screen_share", "screen_share_audio")
	}
	return publish
}

// Rejoin returns fresh credentials for the room the user is in, for a
// device that reconnects or must move to LiveKit. A user who lost access
// to the room is taken out of it.
func (service *Service) Rejoin(ctx context.Context, userID uuid.UUID) (Session, error) {
	room, found := service.rooms.whereIs(userID)
	if !found {
		return Session{}, ErrNotInRoom
	}
	grant, _, err := service.grantIn(ctx, room, userID)
	if err != nil || !grant.Connect {
		service.Leave(ctx, userID)
		return Session{}, ErrNotInRoom
	}
	return service.session(service.rooms.snapshot(room), userID, grant)
}

// Leave takes the user out of their room, if they are in one.
func (service *Service) Leave(ctx context.Context, userID uuid.UUID) {
	service.rooms.mutex.Lock()
	left, found := service.rooms.leaveLocked(userID)
	service.rooms.mutex.Unlock()
	if found {
		service.announce(ctx, left)
	}
}

// Room returns a room the user may see.
func (service *Service) Room(ctx context.Context, room RoomID, userID uuid.UUID) (Snapshot, error) {
	if _, _, err := service.grantIn(ctx, room, userID); err != nil {
		return Snapshot{}, err
	}
	return service.rooms.snapshot(room), nil
}

// ServerRooms returns the server's occupied voice channels.
func (service *Service) ServerRooms(serverID uuid.UUID) []Snapshot {
	return service.rooms.inServer(serverID)
}

// VisibleServerRooms returns the server's occupied voice channels to one
// of its members; anyone else gets ErrNotFound.
func (service *Service) VisibleServerRooms(ctx context.Context, serverID uuid.UUID, userID uuid.UUID) ([]Snapshot, error) {
	members, err := service.dependencies.Channels.ServerMemberIDs(ctx, serverID)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(members, userID) {
		return nil, ErrNotFound
	}
	return service.rooms.inServer(serverID), nil
}
