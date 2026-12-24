package voice

import (
	"encoding/json"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestModerateMuteAndDeafen(t *testing.T) {
	built := newFixture(t)
	built.joinAll(t, lounge, 1, 3)
	yes := true
	no := false

	snapshot, err := built.service.Moderate(ctx, people[0], people[1], Moderation{ServerDeaf: &yes})
	require.NoError(t, err)
	assert.True(t, snapshot.Participants[0].ServerDeaf)
	assert.True(t, snapshot.Participants[0].ServerMute)

	snapshot, err = built.service.Moderate(ctx, people[0], people[1], Moderation{ServerDeaf: &no, ServerMute: &no})
	require.NoError(t, err)
	assert.False(t, snapshot.Participants[0].ServerMute)

	session, err := built.service.Rejoin(ctx, people[2])
	require.NoError(t, err)
	assert.NotNil(t, session.TURN)
	_, err = built.service.Moderate(ctx, people[0], people[2], Moderation{ServerMute: &yes})
	require.NoError(t, err)
	assert.True(t, built.service.rooms.snapshot(lounge).Participants[1].ServerMute)
}

func TestModerateFailures(t *testing.T) {
	built := newFixture(t)
	yes := true
	_, err := built.service.Moderate(ctx, people[0], people[1], Moderation{ServerMute: &yes})
	require.ErrorIs(t, err, ErrNotInRoom)
	built.joinAll(t, conversation, 1, 2)
	_, err = built.service.Moderate(ctx, people[0], people[1], Moderation{ServerMute: &yes})
	require.ErrorIs(t, err, ErrNotInRoom)
	built.joinAll(t, lounge, 1, 3)

	_, err = built.service.Moderate(ctx, people[2], people[1], Moderation{ServerMute: &yes})
	require.ErrorIs(t, err, ErrForbidden)
	_, err = built.service.Moderate(ctx, people[2], people[1], Moderation{ServerDeaf: &yes})
	require.ErrorIs(t, err, ErrForbidden)
	_, err = built.service.Moderate(ctx, uuid.New(), people[1], Moderation{ServerMute: &yes})
	require.ErrorIs(t, err, ErrNotFound)
	_, err = built.service.setServerFlags(stage, people[1], Moderation{})
	require.ErrorIs(t, err, ErrNotInRoom)
}

func TestModerateMove(t *testing.T) {
	built := newFixture(t)
	built.joinAll(t, lounge, 1, 3)
	target := stage.ID

	_, err := built.service.Moderate(ctx, people[0], people[1], Moderation{MoveTo: &target})

	require.NoError(t, err)
	assert.Equal(t, []sentMove{{user: people[1], room: stage}}, built.notifier.moves)
	_, found := built.service.rooms.whereIs(people[1])
	assert.False(t, found, "the device joins the new room itself")
}

func TestModerateMoveFailures(t *testing.T) {
	built := newFixture(t)
	built.joinAll(t, lounge, 1, 3)
	moves := map[string]struct {
		moderator uuid.UUID
		to        uuid.UUID
		prepare   func()
		want      error
	}{
		"without move permission": {people[2], stage.ID, func() {}, ErrForbidden},
		"to a missing channel":    {people[0], uuid.New(), func() {}, ErrNotFound},
		"to another server":       {people[0], elsewhere.ID, func() {}, ErrForbidden},
		"without move in the target": {people[0], stage.ID, func() {
			built.channels.set(stage, people[0], func(grant *ChannelGrant) { grant.Move = false })
		}, ErrForbidden},
		"when the target may not connect": {people[0], stage.ID, func() {
			built.channels.set(stage, people[0], func(grant *ChannelGrant) { grant.Move = true })
			built.channels.set(stage, people[1], func(grant *ChannelGrant) { grant.Connect = false })
		}, ErrForbidden},
	}
	for _, name := range []string{"without move permission", "to a missing channel", "to another server", "without move in the target", "when the target may not connect"} {
		move := moves[name]
		move.prepare()
		_, err := built.service.Moderate(ctx, move.moderator, people[1], Moderation{MoveTo: &move.to})
		require.ErrorIs(t, err, move.want, name)
	}
	assert.Empty(t, built.notifier.moves)
}

func TestRelay(t *testing.T) {
	built := newFixture(t)
	built.joinAll(t, lounge, 1, 3)
	data := json.RawMessage(`{"sdp":"offer"}`)

	err := built.service.Relay(ctx, people[1], people[2], Signal{Room: lounge, From: people[5], Data: data})

	require.NoError(t, err)
	assert.Equal(t, []Signal{{Room: lounge, From: people[1], Data: data}}, built.notifier.signals[people[2]])
}

func TestRelayRefusals(t *testing.T) {
	built := newFixture(t)
	built.joinAll(t, lounge, 1, 3)
	built.joinAll(t, stage, 3, 4)
	data := json.RawMessage(`{}`)
	big := json.RawMessage(make([]byte, maximumSignal+1))

	require.ErrorIs(t, built.service.Relay(ctx, people[1], people[1], Signal{Room: lounge, Data: data}), ErrForbidden)
	require.ErrorIs(t, built.service.Relay(ctx, people[1], people[2], Signal{Room: lounge}), ErrForbidden)
	require.ErrorIs(t, built.service.Relay(ctx, people[1], people[2], Signal{Room: lounge, Data: big}), ErrForbidden)
	require.ErrorIs(t, built.service.Relay(ctx, people[1], people[3], Signal{Room: lounge, Data: data}), ErrNotInRoom)
	require.ErrorIs(t, built.service.Relay(ctx, people[6], people[1], Signal{Room: lounge, Data: data}), ErrNotInRoom)
	require.ErrorIs(t, built.service.Relay(ctx, people[1], people[6], Signal{Room: lounge, Data: data}), ErrNotInRoom)
	require.ErrorIs(t, built.service.Relay(ctx, people[1], people[2], Signal{Room: stage, Data: data}), ErrNotInRoom)
	built.joinAll(t, lounge, 3, 6)
	require.ErrorIs(t, built.service.Relay(ctx, people[1], people[2], Signal{Room: lounge, Data: data}), ErrNotInRoom, "LiveKit rooms carry no signalling")
	assert.Empty(t, built.notifier.signals)
}

func TestConcurrentUse(t *testing.T) {
	built := newFixture(t)
	done := make(chan struct{})
	for _, person := range people {
		go func() {
			defer func() { done <- struct{}{} }()
			_, _ = built.service.Join(ctx, lounge, person)
			_, _ = built.service.SetSelf(ctx, person, SelfState{Video: true})
			_ = built.service.ServerRooms(testServer)
			built.service.Leave(ctx, person)
		}()
	}
	for range people {
		<-done
	}
	assert.Empty(t, built.service.ServerRooms(testServer))
}
