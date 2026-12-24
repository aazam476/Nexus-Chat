package voice

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRebalanceMovesMeshesThePolicyNoLongerAllows(t *testing.T) {
	built := newFixture(t)
	built.joinAll(t, lounge, 1, 3)
	built.joinAll(t, conversation, 0, 1)
	built.settings.mode = ModeSFU
	announced := len(built.notifier.states)

	require.NoError(t, built.service.Rebalance(ctx))

	require.Len(t, built.notifier.transports, 2)
	moved := []RoomID{}
	for _, sent := range built.notifier.transports {
		assert.Equal(t, TransportSFU, sent.transport)
		moved = append(moved, sent.room)
	}
	assert.ElementsMatch(t, []RoomID{lounge, conversation}, moved)
	room, err := built.service.Room(ctx, lounge, people[1])
	require.NoError(t, err)
	assert.Equal(t, TransportSFU, room.Transport)
	assert.Len(t, built.notifier.states, announced+2)

	require.NoError(t, built.service.Rebalance(ctx))
	assert.Len(t, built.notifier.transports, 2, "calls on LiveKit stay there")
}

func TestRebalanceLeavesCallsThatStillFit(t *testing.T) {
	built := newFixture(t)
	built.joinAll(t, lounge, 1, 3)

	require.NoError(t, built.service.Rebalance(ctx))
	built.settings.mode = ModeSFU
	built.settings.err = errBroken

	require.ErrorIs(t, built.service.Rebalance(ctx), errBroken)
	assert.Empty(t, built.notifier.transports)
}
