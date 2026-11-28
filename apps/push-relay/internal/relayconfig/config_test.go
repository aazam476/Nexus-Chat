package relayconfig

import (
	"log/slog"
	"maps"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func environment(values map[string]string) Getenv {
	return func(name string) string { return values[name] }
}

// minimal is the smallest configuration the relay serves with.
func minimal() map[string]string {
	return map[string]string{
		"DATABASE_URL":             "postgres://relay@db/relay",
		"TOKEN_KEY_FILE":           "/run/secrets/token.key",
		"APP_IDS":                  "fcm:chat.nexus.app",
		"FCM_SERVICE_ACCOUNT_FILE": "/run/secrets/fcm.json",
	}
}

func with(changes map[string]string) map[string]string {
	values := minimal()
	maps.Copy(values, changes)
	return values
}

func TestLoadDefaults(t *testing.T) {
	config, err := Load(environment(minimal()))

	require.NoError(t, err)
	assert.Equal(t, Config{
		Port: DefaultPort, LogLevel: slog.LevelInfo,
		DatabaseURL: "postgres://relay@db/relay", TokenKeyFile: "/run/secrets/token.key",
		Apps:                  map[string][]string{"fcm": {"chat.nexus.app"}},
		FCMServiceAccountFile: "/run/secrets/fcm.json",
	}, config)
}

func TestLoadReadsEveryVariable(t *testing.T) {
	config, err := Load(environment(with(map[string]string{
		"PORT": "9000", "LOG_LEVEL": "warn", "CLIENT_IP_HEADER": "Fly-Client-IP",
		"APP_IDS":       " apns:chat.nexus.app , apns:chat.nexus.app.beta,,fcm:chat.nexus.app ",
		"APNS_KEY_FILE": "/run/secrets/apns.p8", "APNS_KEY_ID": "ABC123", "APNS_TEAM_ID": "TEAM",
		"APNS_ENVIRONMENT": "sandbox",
	})))

	require.NoError(t, err)
	assert.Equal(t, 9000, config.Port)
	assert.Equal(t, slog.LevelWarn, config.LogLevel)
	assert.Equal(t, "Fly-Client-IP", config.ClientIPHeader)
	assert.Equal(t, map[string][]string{
		"apns": {"chat.nexus.app", "chat.nexus.app.beta"}, "fcm": {"chat.nexus.app"},
	}, config.Apps)
	assert.Equal(t, &APNs{KeyFile: "/run/secrets/apns.p8", KeyID: "ABC123", TeamID: "TEAM", Sandbox: true}, config.APNs)
}

func TestLoadAPNsProductionIsTheDefault(t *testing.T) {
	for _, environmentName := range []string{"", "production"} {
		config, err := Load(environment(with(map[string]string{
			"APNS_KEY_FILE": "k", "APNS_KEY_ID": "i", "APNS_TEAM_ID": "t", "APNS_ENVIRONMENT": environmentName,
		})))
		require.NoError(t, err)
		assert.False(t, config.APNs.Sandbox)
	}
}

func TestLoadRejectsInvalidValues(t *testing.T) {
	tests := map[string]struct {
		values  map[string]string
		message string
	}{
		"port not a number":    {with(map[string]string{"PORT": "abc"}), "PORT"},
		"port zero":            {with(map[string]string{"PORT": "0"}), "PORT"},
		"port too large":       {with(map[string]string{"PORT": "70000"}), "PORT"},
		"bad log level":        {with(map[string]string{"LOG_LEVEL": "chatty"}), "LOG_LEVEL"},
		"no database":          {with(map[string]string{"DATABASE_URL": " "}), "DATABASE_URL is required"},
		"no token key":         {with(map[string]string{"TOKEN_KEY_FILE": ""}), "TOKEN_KEY_FILE is required"},
		"no apps":              {with(map[string]string{"APP_IDS": ""}), "at least one app"},
		"unknown platform":     {with(map[string]string{"APP_IDS": "wns:chat"}), "APP_IDS entry"},
		"missing app id":       {with(map[string]string{"APP_IDS": "fcm:"}), "APP_IDS entry"},
		"no colon":             {with(map[string]string{"APP_IDS": "chat.nexus.app"}), "APP_IDS entry"},
		"FCM app, no account":  {with(map[string]string{"FCM_SERVICE_ACCOUNT_FILE": ""}), "FCM_SERVICE_ACCOUNT_FILE is required"},
		"APNs app, no key":     {with(map[string]string{"APP_IDS": "apns:chat"}), "APNS_KEY_FILE, APNS_KEY_ID and APNS_TEAM_ID are required"},
		"APNs partly set":      {with(map[string]string{"APNS_KEY_FILE": "k", "APNS_KEY_ID": "i"}), "must be set together"},
		"APNs bad environment": {with(map[string]string{"APNS_ENVIRONMENT": "staging"}), "APNS_ENVIRONMENT"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := Load(environment(test.values))

			assert.ErrorContains(t, err, test.message)
		})
	}
}

func TestLoadReportsAllProblems(t *testing.T) {
	_, err := Load(environment(map[string]string{"PORT": "x", "LOG_LEVEL": "y"}))

	require.Error(t, err)
	for _, name := range []string{"PORT", "LOG_LEVEL", "DATABASE_URL", "TOKEN_KEY_FILE", "APP_IDS"} {
		assert.Contains(t, err.Error(), name)
	}
}

func TestLoadDatabaseURL(t *testing.T) {
	url, err := LoadDatabaseURL(environment(map[string]string{"DATABASE_URL": " postgres://db "}))
	require.NoError(t, err)
	assert.Equal(t, "postgres://db", url)

	_, err = LoadDatabaseURL(environment(nil))
	assert.ErrorContains(t, err, "DATABASE_URL is required")
}
