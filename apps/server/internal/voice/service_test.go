package voice

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var ctx = context.Background()

func TestJoinStartsAMesh(t *testing.T) {
	built := newFixture(t)

	session, err := built.service.Join(ctx, lounge, people[1])

	require.NoError(t, err)
	assert.Equal(t, TransportP2P, session.Snapshot.Transport)
	require.NotNil(t, session.TURN)
	assert.Empty(t, session.LiveKitToken)
	assert.True(t, session.May.Connect)
	require.NotNil(t, session.Snapshot.ServerID)
	assert.Equal(t, testServer, *session.Snapshot.ServerID)
	assert.Equal(t, []State{{UserID: people[1], JoinedAt: fixtureTime}}, session.Snapshot.Participants)
	sent := built.notifier.lastState()
	assert.Equal(t, people, sent.audience)
	assert.Equal(t, session.Snapshot, sent.room)
}

func TestJoinOverTheCapMovesTheRoomToLiveKit(t *testing.T) {
	built := newFixture(t)
	built.joinAll(t, lounge, 1, 5)

	session, err := built.service.Join(ctx, lounge, people[5])

	require.NoError(t, err)
	assert.Equal(t, TransportSFU, session.Snapshot.Transport)
	assert.NotEmpty(t, session.LiveKitToken)
	assert.Nil(t, session.TURN)
	require.Len(t, built.notifier.transports, 1)
	sent := built.notifier.transports[0]
	assert.ElementsMatch(t, people[1:6], sent.participants)
	assert.Equal(t, lounge, sent.room)
	assert.Equal(t, TransportSFU, sent.transport)
}

func TestJoinP2POnlyRefusesOverTheCap(t *testing.T) {
	built := newFixture(t)
	built.settings.mode = ModeP2P
	built.joinAll(t, lounge, 1, 5)

	_, err := built.service.Join(ctx, lounge, people[5])

	require.ErrorIs(t, err, ErrFull)
	assert.Len(t, built.service.rooms.snapshot(lounge).Participants, 4)
}

func TestJoinSFUModeSkipsTheTURNProbe(t *testing.T) {
	built := newFixture(t)
	built.settings.mode = ModeSFU
	built.turn.healthy = false

	session, err := built.service.Join(ctx, lounge, people[1])

	require.NoError(t, err)
	assert.Equal(t, TransportSFU, session.Snapshot.Transport)
}

func TestJoinFailures(t *testing.T) {
	built := newFixture(t)
	built.channels.set(stage, people[2], func(grant *ChannelGrant) { grant.Connect = false })

	_, err := built.service.Join(ctx, RoomID{Kind: KindChannel, ID: uuid.New()}, people[1])
	require.ErrorIs(t, err, ErrNotFound)
	_, err = built.service.Join(ctx, stage, people[2])
	require.ErrorIs(t, err, ErrForbidden)
	_, err = built.service.Join(ctx, conversation, people[5])
	require.ErrorIs(t, err, ErrNotFound)
	built.settings.err = errBroken
	_, err = built.service.Join(ctx, lounge, people[1])
	require.ErrorIs(t, err, errBroken)
	assert.Empty(t, built.notifier.states)
}

func TestJoinAgainChangesNothing(t *testing.T) {
	built := newFixture(t)
	built.joinAll(t, lounge, 1, 2)

	session, err := built.service.Join(ctx, lounge, people[1])

	require.NoError(t, err)
	assert.Len(t, session.Snapshot.Participants, 1)
}

func TestJoinAnotherRoomLeavesTheFirst(t *testing.T) {
	built := newFixture(t)
	built.joinAll(t, lounge, 1, 2)

	_, err := built.service.Join(ctx, stage, people[1])

	require.NoError(t, err)
	left := built.notifier.states[len(built.notifier.states)-2]
	assert.Equal(t, lounge, left.room.Room)
	assert.Empty(t, left.room.Participants)
	require.NotNil(t, left.room.ServerID, "an emptied channel still reaches its server")
	assert.Equal(t, people, left.audience)
	assert.Empty(t, built.service.ServerRooms(testServer)[0].Participants[1:])
	assert.Equal(t, stage, built.service.ServerRooms(testServer)[0].Room)
}

func TestConversationCalls(t *testing.T) {
	built := newFixture(t)

	session, err := built.service.Join(ctx, conversation, people[1])

	require.NoError(t, err)
	assert.Nil(t, session.Snapshot.ServerID)
	assert.Equal(t, conversationGrant(), session.May)
	assert.Equal(t, people[:3], built.notifier.lastState().audience)
	snapshot, err := built.service.Room(ctx, conversation, people[2])
	require.NoError(t, err)
	assert.Len(t, snapshot.Participants, 1)
	_, err = built.service.Room(ctx, conversation, people[6])
	require.ErrorIs(t, err, ErrNotFound)
}

func TestLiveKitSourcesFollowPermissions(t *testing.T) {
	assert.Equal(t, []string{"microphone", "camera", "screen_share", "screen_share_audio"},
		sources(ChannelGrant{Speak: true, Video: true, Screen: true}, State{}))
	assert.Nil(t, sources(ChannelGrant{Speak: true}, State{ServerMute: true}))
	assert.Nil(t, sources(ChannelGrant{}, State{}))
}

func TestRejoin(t *testing.T) {
	built := newFixture(t)
	_, err := built.service.Rejoin(ctx, people[1])
	require.ErrorIs(t, err, ErrNotInRoom)
	built.joinAll(t, lounge, 1, 3)

	session, err := built.service.Rejoin(ctx, people[1])
	require.NoError(t, err)
	assert.NotNil(t, session.TURN)

	built.channels.set(lounge, people[2], func(grant *ChannelGrant) { grant.Connect = false })
	_, err = built.service.Rejoin(ctx, people[2])
	require.ErrorIs(t, err, ErrNotInRoom)
	assert.Len(t, built.service.rooms.snapshot(lounge).Participants, 1)
}

func TestLeaveAndDisconnect(t *testing.T) {
	built := newFixture(t)
	built.joinAll(t, lounge, 1, 3)
	before := len(built.notifier.states)

	built.service.Leave(ctx, people[1])
	built.service.Disconnected(ctx, people[2])
	built.service.Leave(ctx, people[3])

	assert.Len(t, built.notifier.states, before+2)
	assert.Empty(t, built.service.ServerRooms(testServer))
	assert.Empty(t, built.notifier.lastState().room.Transport)
}

func TestAnnounceSkipsWhenTheAudienceFails(t *testing.T) {
	built := newFixture(t)
	built.channels.members = errBroken

	built.joinAll(t, lounge, 1, 2)

	assert.Empty(t, built.notifier.states)
}

func TestSetSelf(t *testing.T) {
	built := newFixture(t)
	built.joinAll(t, lounge, 1, 3)

	snapshot, err := built.service.SetSelf(ctx, people[1], SelfState{Deaf: true, Video: true})

	require.NoError(t, err)
	assert.Equal(t, State{UserID: people[1], SelfMute: true, SelfDeaf: true, Video: true, JoinedAt: fixtureTime}, snapshot.Participants[0])
	assert.Equal(t, TransportP2P, snapshot.Transport)
	assert.Equal(t, snapshot, built.notifier.lastState().room)
}

func TestSetSelfVideoMovesABusyMeshToLiveKit(t *testing.T) {
	built := newFixture(t)
	built.joinAll(t, lounge, 1, 5)
	for _, person := range people[1:4] {
		_, err := built.service.SetSelf(ctx, person, SelfState{Video: true})
		require.NoError(t, err)
	}
	assert.Empty(t, built.notifier.transports)

	snapshot, err := built.service.SetSelf(ctx, people[4], SelfState{Screen: true})

	require.NoError(t, err)
	assert.Equal(t, TransportSFU, snapshot.Transport)
	require.Len(t, built.notifier.transports, 1)
}

func TestSetSelfInP2POnlyKeepsTheMesh(t *testing.T) {
	built := newFixture(t)
	built.settings.mode = ModeP2P
	built.settings.cap = 2
	built.joinAll(t, lounge, 1, 3)

	snapshot, err := built.service.SetSelf(ctx, people[1], SelfState{Video: true})

	require.NoError(t, err)
	assert.Equal(t, TransportP2P, snapshot.Transport)
}

func TestSetSelfFailures(t *testing.T) {
	built := newFixture(t)
	_, err := built.service.SetSelf(ctx, people[1], SelfState{})
	require.ErrorIs(t, err, ErrNotInRoom)
	built.joinAll(t, lounge, 1, 3)
	built.channels.set(lounge, people[1], func(grant *ChannelGrant) { grant.Video, grant.Screen = false, false })

	_, err = built.service.SetSelf(ctx, people[1], SelfState{Video: true})
	require.ErrorIs(t, err, ErrForbidden)
	_, err = built.service.SetSelf(ctx, people[1], SelfState{Screen: true})
	require.ErrorIs(t, err, ErrForbidden)
	built.channels.set(lounge, people[2], func(grant *ChannelGrant) { *grant = ChannelGrant{} })
	delete(built.channels.grants[lounge.ID], people[2])
	_, err = built.service.SetSelf(ctx, people[2], SelfState{})
	require.ErrorIs(t, err, ErrNotFound)
	built.settings.err = errBroken
	_, err = built.service.SetSelf(ctx, people[1], SelfState{})
	require.ErrorIs(t, err, errBroken)
	_, _, err = built.service.apply(stage, people[1], SelfState{}, Policy{})
	require.ErrorIs(t, err, ErrNotInRoom)
}
