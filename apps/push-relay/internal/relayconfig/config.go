package relayconfig

import (
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
)

// DefaultPort is the relay's listening port when PORT is not set.
const DefaultPort = 8090

// Config holds the relay's boot settings.
type Config struct {
	// Port is the plain-HTTP listening port. TLS is terminated by the
	// hosting platform's load balancer (docs/push-notifications.md §4).
	Port int
	// LogLevel controls log verbosity. Logs never contain payloads, tokens
	// or handles at any level.
	LogLevel slog.Level
	// DatabaseURL is the PostgreSQL connection URL.
	DatabaseURL string
	// TokenKeyFile holds the base64 AES-256 key that encrypts stored push
	// tokens (§3). Keep it in the host's secret manager.
	TokenKeyFile string
	// ClientIPHeader names the header the load balancer puts the client
	// address in, for per-IP registration limits. Empty means the
	// connection's address.
	ClientIPHeader string
	// Apps lists the app IDs served on each platform ("apns", "fcm").
	Apps map[string][]string
	// APNs is set when APNs credentials are configured.
	APNs *APNs
	// FCMServiceAccountFile is the Google service account JSON key, or ""
	// when FCM is not configured.
	FCMServiceAccountFile string
}

// APNs holds the publisher's APNs credentials.
type APNs struct {
	// KeyFile is the .p8 key file from Apple.
	KeyFile string
	KeyID   string
	TeamID  string
	// Sandbox sends to Apple's development environment, for debug builds.
	Sandbox bool
}

// Getenv looks up an environment variable; os.Getenv satisfies it.
type Getenv func(name string) string

// Load reads and validates everything the relay needs to serve, reporting
// every problem at once.
func Load(getenv Getenv) (Config, error) {
	var problems []error
	config := Config{Port: DefaultPort, LogLevel: slog.LevelInfo}
	problems = append(problems, readBasics(getenv, &config)...)
	config.DatabaseURL = strings.TrimSpace(getenv("DATABASE_URL"))
	if config.DatabaseURL == "" {
		problems = append(problems, errors.New("DATABASE_URL is required"))
	}
	config.TokenKeyFile = strings.TrimSpace(getenv("TOKEN_KEY_FILE"))
	if config.TokenKeyFile == "" {
		problems = append(problems, errors.New("TOKEN_KEY_FILE is required"))
	}
	config.ClientIPHeader = strings.TrimSpace(getenv("CLIENT_IP_HEADER"))
	problems = append(problems, readPlatforms(getenv, &config)...)
	if len(problems) > 0 {
		return Config{}, fmt.Errorf("invalid configuration: %w", errors.Join(problems...))
	}
	return config, nil
}

// LoadDatabaseURL reads only DATABASE_URL, for the operator commands.
func LoadDatabaseURL(getenv Getenv) (string, error) {
	url := strings.TrimSpace(getenv("DATABASE_URL"))
	if url == "" {
		return "", errors.New("invalid configuration: DATABASE_URL is required")
	}
	return url, nil
}

func readBasics(getenv Getenv, config *Config) []error {
	var problems []error
	if value := strings.TrimSpace(getenv("PORT")); value != "" {
		port, err := strconv.Atoi(value)
		if err != nil || port < 1 || port > 65535 {
			problems = append(problems, fmt.Errorf("PORT %q must be a number between 1 and 65535", value))
		}
		config.Port = port
	}
	if value := strings.TrimSpace(getenv("LOG_LEVEL")); value != "" {
		if err := config.LogLevel.UnmarshalText([]byte(value)); err != nil {
			problems = append(problems, fmt.Errorf("LOG_LEVEL %q must be debug, info, warn or error", value))
		}
	}
	return problems
}
