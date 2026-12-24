package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestMediaAddresses(t *testing.T) {
	var config Config
	require.NoError(t, readMediaAddresses(environment(map[string]string{}), &config))
	assert.Equal(t, DefaultLiveKitURL, config.LiveKitURL.String())
	assert.Equal(t, DefaultTURNAddress, config.TURNAddress)

	bad := []struct{ name, value string }{
		{"LIVEKIT_URL", "ftp://livekit"},
		{"LIVEKIT_URL", "http://livekit:7880/rtc"},
		{"LIVEKIT_URL", "http://%zz"},
		{"TURN_ADDRESS", "coturn"},
		{"TURN_ADDRESS", ":3479"},
	}
	for _, setting := range bad {
		err := readMediaAddresses(environment(map[string]string{setting.name: setting.value}), &Config{})
		require.ErrorContains(t, err, setting.name, setting.value)
	}
	_, err := Load(environment(map[string]string{"TURN_ADDRESS": "coturn"}))
	require.ErrorContains(t, err, "TURN_ADDRESS")
}
