package instanceconfig

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aazam476/nexus-chat/apps/server/internal/platform/clock"
)

func TestVoicePolicy(t *testing.T) {
	service := NewService(&fakeSettingsStore{values: map[string][]byte{}}, clock.Fixed{}, "")
	policy, err := service.Voice(t.Context())
	require.NoError(t, err)
	assert.Equal(t, VoicePolicy{Mode: VoiceAuto, P2PCap: 6}, policy, "Auto with a cap of six by default")

	require.NoError(t, service.SetVoice(t.Context(), VoicePolicy{Mode: VoiceP2P, P2PCap: 8}))
	mode, limit, err := service.VoiceSettings(t.Context())
	require.NoError(t, err)
	assert.Equal(t, VoiceP2P, mode)
	assert.Equal(t, 8, limit)
	require.NoError(t, service.SetVoice(t.Context(), VoicePolicy{Mode: VoiceSFU, P2PCap: 2}))

	for _, bad := range []VoicePolicy{{Mode: "loud", P2PCap: 4}, {Mode: VoiceAuto, P2PCap: 1}, {Mode: VoiceAuto, P2PCap: 9}} {
		require.ErrorIs(t, service.SetVoice(t.Context(), bad), ErrInvalidVoice)
	}
}
