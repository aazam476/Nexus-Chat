package servers

import (
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aazam476/nexus-chat/apps/server/internal/permissions"
	"github.com/aazam476/nexus-chat/apps/server/internal/voice"
)

func TestVoiceChannelGrants(t *testing.T) {
	f := newFixture(t)
	ada, sam, outsider := f.user(t, "ada"), f.user(t, "sam"), f.user(t, "eve")
	details := f.server(t, ada, sam)
	owner := Scope{details.Server.ID, ada}
	lounge := channelNamed(t, details, "General")
	text := channelNamed(t, details, "general")

	everything, err := f.service.VoiceChannel(t.Context(), lounge.ID, ada)
	require.NoError(t, err)
	assert.Equal(t, voice.ChannelGrant{ServerID: details.Server.ID, Connect: true, Speak: true, Video: true, Screen: true, Mute: true, Deafen: true, Move: true}, everything)
	member, err := f.service.VoiceChannel(t.Context(), lounge.ID, sam)
	require.NoError(t, err)
	assert.Equal(t, voice.ChannelGrant{ServerID: details.Server.ID, Connect: true, Speak: true, Video: true, Screen: true}, member)

	require.NoError(t, f.service.SetOverride(t.Context(), owner, lounge.ID, Override{TargetKind: TargetMember, TargetID: sam, Deny: permissions.Speak | permissions.Video}))
	limited, err := f.service.VoiceChannel(t.Context(), lounge.ID, sam)
	require.NoError(t, err)
	assert.False(t, limited.Speak)
	assert.False(t, limited.Video)
	assert.True(t, limited.Connect)

	require.NoError(t, f.service.SetOverride(t.Context(), owner, lounge.ID, Override{TargetKind: TargetMember, TargetID: sam, Deny: permissions.ViewChannel}))
	for name, lookup := range map[string]struct{ channel, user uuid.UUID }{
		"a hidden channel":  {lounge.ID, sam},
		"a text channel":    {text.ID, ada},
		"a missing channel": {uuid.New(), ada},
		"a non-member":      {lounge.ID, outsider},
	} {
		_, err := f.service.VoiceChannel(t.Context(), lookup.channel, lookup.user)
		require.ErrorIs(t, err, voice.ErrNotFound, name)
	}

	members, err := f.service.ServerMemberIDs(t.Context(), details.Server.ID)
	require.NoError(t, err)
	assert.ElementsMatch(t, []uuid.UUID{ada, sam}, members)
}
