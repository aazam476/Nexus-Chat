package voice

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aazam476/nexus-chat/apps/server/internal/api"
)

func TestAPhoneMovesItsCallToLiveKit(t *testing.T) {
	built := newFixture(t)
	built.joinAll(t, lounge, 1, 3)
	require.Equal(t, TransportP2P, built.service.rooms.snapshot(lounge).Transport)

	session, err := built.service.JoinFrom(ctx, lounge, people[3], Device{LiveKitOnly: true})

	require.NoError(t, err)
	assert.Equal(t, TransportSFU, session.Snapshot.Transport)
	assert.NotEmpty(t, session.LiveKitToken)
	require.Len(t, built.notifier.transports, 1)
	assert.ElementsMatch(t, people[1:4], built.notifier.transports[0].participants)
}

func TestAPhoneStartsItsCallOnLiveKit(t *testing.T) {
	built := newFixture(t)
	_, err := built.service.JoinFrom(ctx, lounge, people[1], Device{LiveKitOnly: true})
	require.NoError(t, err)

	session, err := built.service.Join(ctx, lounge, people[2])

	require.NoError(t, err)
	assert.Equal(t, TransportSFU, session.Snapshot.Transport)
	assert.Empty(t, built.notifier.transports, "nobody had to move")
}

func TestDirectOnlyInstancesRefusePhones(t *testing.T) {
	built := newFixture(t)
	built.settings.mode = ModeP2P
	handler := built.handler(&fakeAdminSettings{}, fakeUsers{})

	response, err := handler.JoinVoice(as(people[1]), api.JoinVoiceRequestObject{
		Body: &api.VoiceJoin{Room: lounge.String(), LiveKitOnly: new(true)},
	})

	require.NoError(t, err)
	refused, ok := response.(api.JoinVoice409JSONResponse)
	require.True(t, ok)
	assert.Equal(t, "call_direct_only", refused.Code)
	assert.Empty(t, built.service.rooms.snapshot(lounge).Participants)
}
