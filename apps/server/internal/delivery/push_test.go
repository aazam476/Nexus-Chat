package delivery

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type recordingPusher struct {
	sent []SentMessage
}

func (pusher *recordingPusher) MessageSent(_ context.Context, sent SentMessage) {
	pusher.sent = append(pusher.sent, sent)
}

func TestEveryStoredMessageIsOfferedForPush(t *testing.T) {
	setup := newThreadSetup(t)
	pusher := &recordingPusher{}
	setup.f.service.dependencies.Pusher = pusher

	_, err := setup.f.service.SendToChannel(t.Context(), setup.ref(setup.sam), setup.outgoing(uuid.New()))
	require.NoError(t, err)
	replyID, err := setup.reply(t, setup.sam)
	require.NoError(t, err)
	_, err = setup.f.service.SendToChannel(t.Context(), setup.ref(setup.sam), Outgoing{Message: privateMessage(setup.group, 0, 1)})
	require.NoError(t, err)

	require.Len(t, pusher.sent, 3)
	assert.Equal(t, setup.sam, pusher.sent[0].SenderID)
	assert.Equal(t, &setup.channel, pusher.sent[0].ChannelID)
	assert.Nil(t, pusher.sent[0].ThreadRootID)
	assert.Equal(t, []byte("sealed"), pusher.sent[0].Archive)
	assert.Equal(t, &replyID, pusher.sent[1].MessageID)
	assert.Equal(t, &setup.root, pusher.sent[1].ThreadRootID)
	assert.Nil(t, pusher.sent[2].MessageID, "no archive copy, nothing to carry")
	assert.Nil(t, pusher.sent[2].Archive)
}

func TestARefusedMessageIsNotOffered(t *testing.T) {
	setup := newThreadSetup(t)
	pusher := &recordingPusher{}
	setup.f.service.dependencies.Pusher = pusher
	setup.f.grants.grant.MaySend = false

	_, err := setup.f.service.SendToChannel(t.Context(), setup.ref(setup.sam), setup.outgoing(uuid.New()))

	require.Error(t, err)
	assert.Empty(t, pusher.sent)
}
