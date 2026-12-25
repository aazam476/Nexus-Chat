package config

import (
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/mail"
	"net/url"
	"strconv"
	"strings"
)

// Default values used when an optional variable is not set.
const (
	DefaultHTTPPort         = 8080
	DefaultHTTPSPort        = 8443
	DefaultDataDirectory    = "/data"
	DefaultPostgresHost     = "postgres"
	DefaultPostgresPort     = 5432
	DefaultPostgresUser     = "nexuschat"
	DefaultPostgresDatabase = "nexuschat"
	// DefaultGroupDMMaxMembers is the largest group DM (spec §4.3).
	DefaultGroupDMMaxMembers = 25
	// MaximumGroupDMMembers bounds GROUP_DM_MAX_MEMBERS: every member's
	// devices join one MLS group, and the delivery service sends each
	// message to all of them.
	MaximumGroupDMMembers = 100
)

// Config holds every setting the server needs before it can reach the
// database. It is created once in main and passed to constructors.
type Config struct {
	// AdminEmail receives operational warnings such as certificate expiry.
	AdminEmail string
	// Domain is the public domain, for example "chat.example.com". It may be
	// empty until the admin sets it in the setup wizard.
	Domain string
	// HTTPPort is the plain-HTTP listening port.
	HTTPPort int
	// HTTPSPort is used only after an admin uploads a certificate.
	HTTPSPort int
	// DataDirectory holds generated secrets and, by default, uploaded files.
	DataDirectory string
	// WebDirectory holds the web client's build; empty serves the API only.
	// The image sets it, so self-hosters never need to.
	WebDirectory string
	// DatabaseURL is a PostgreSQL connection string.
	DatabaseURL string
	// TrustedProxies lists the networks whose X-Forwarded-* headers we trust.
	TrustedProxies TrustedProxies
	// LogLevel controls log verbosity.
	LogLevel slog.Level
	// GroupDMMaxMembers is the largest group DM, counting its creator.
	GroupDMMaxMembers int
	// PushRelayURL is the push relay the store apps' notifications go
	// through (docs/push-notifications.md); empty until one is configured.
	PushRelayURL string
	// LiveKitURL is LiveKit's signalling server, which /livekit forwards to.
	LiveKitURL *url.URL
	// TURNAddress is coturn's host:port, probed to decide whether P2P calls
	// can be offered.
	TURNAddress string
	// FederationCAFile is an extra PEM certificate authority trusted for
	// other instances (FEDERATION_CA_FILE), for test networks with their
	// own CA; empty trusts the system's CAs only.
	FederationCAFile string
	// FederationAllowPrivate also reaches instances at private and local
	// addresses (FEDERATION_ALLOW_PRIVATE_ADDRESSES), for a federation
	// inside one network. Off, a hostile domain cannot use this instance to
	// reach its own network.
	FederationAllowPrivate bool
}

// Getenv looks up an environment variable. os.Getenv satisfies it; tests
// pass a map lookup instead so they never touch the real environment.
type Getenv func(name string) string

// Load reads and validates the configuration. It reports every problem at
// once so an admin can fix their .env file in a single pass.
func Load(getenv Getenv) (Config, error) {
	var problems []error
	collect := func(err error) {
		if err != nil {
			problems = append(problems, err)
		}
	}

	config := Config{
		Domain:        strings.TrimSpace(getenv("DOMAIN")),
		DataDirectory: stringOrDefault(getenv("DATA_DIR"), DefaultDataDirectory),
		WebDirectory:  strings.TrimSpace(getenv("WEB_DIR")),
	}
	var err error

	config.AdminEmail, err = parseAdminEmail(getenv("ADMIN_EMAIL"))
	collect(err)
	config.HTTPPort, err = parsePort("HTTP_PORT", getenv("HTTP_PORT"), DefaultHTTPPort)
	collect(err)
	config.HTTPSPort, err = parsePort("HTTPS_PORT", getenv("HTTPS_PORT"), DefaultHTTPSPort)
	collect(err)
	config.TrustedProxies, err = ParseTrustedProxies(getenv("TRUSTED_PROXIES"))
	collect(err)
	config.LogLevel, err = parseLogLevel(getenv("LOG_LEVEL"))
	collect(err)
	config.GroupDMMaxMembers, err = parseGroupSize(getenv("GROUP_DM_MAX_MEMBERS"))
	collect(err)
	config.DatabaseURL, err = databaseURL(getenv)
	collect(err)
	config.PushRelayURL, err = parsePushRelayURL(getenv("PUSH_RELAY_URL"))
	collect(err)
	collect(readMediaAddresses(getenv, &config))
	config.FederationCAFile = getenv("FEDERATION_CA_FILE")
	config.FederationAllowPrivate, err = parseSwitch("FEDERATION_ALLOW_PRIVATE_ADDRESSES", getenv("FEDERATION_ALLOW_PRIVATE_ADDRESSES"))
	collect(err)
	collect(ValidateDomain(config.Domain))

	if len(problems) > 0 {
		return Config{}, fmt.Errorf("invalid configuration: %w", errors.Join(problems...))
	}
	return config, nil
}

// parsePushRelayURL accepts an empty value or an https:// URL with no path,
// query or credentials. Plain HTTP is allowed only for a loopback relay, for
// development and tests.
func parsePushRelayURL(value string) (string, error) {
	value = strings.TrimSuffix(strings.TrimSpace(value), "/")
	if value == "" {
		return "", nil
	}
	parsed, err := url.Parse(value)
	if err != nil || !relayURLShape(parsed) {
		return "", fmt.Errorf("PUSH_RELAY_URL %q must be an https:// URL such as https://push.example.com", value)
	}
	return value, nil
}

// relayURLShape accepts a bare origin: https, or http to a loopback host.
func relayURLShape(parsed *url.URL) bool {
	if parsed.Host == "" || parsed.User != nil || parsed.Path != "" || parsed.RawQuery != "" {
		return false
	}
	return parsed.Scheme == "https" || (parsed.Scheme == "http" && isLoopbackHost(parsed.Hostname()))
}

func isLoopbackHost(host string) bool {
	address := net.ParseIP(host)
	return host == "localhost" || (address != nil && address.IsLoopback())
}

func parseAdminEmail(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", errors.New("ADMIN_EMAIL is required")
	}
	address, err := mail.ParseAddress(value)
	// ParseAddress accepts "Name <a@b>"; we want the bare address only.
	if err != nil || address.Address != value {
		return "", fmt.Errorf("ADMIN_EMAIL %q is not a valid email address", value)
	}
	return value, nil
}

// parseGroupSize reads GROUP_DM_MAX_MEMBERS: 3 (the smallest group DM) to
// MaximumGroupDMMembers, or the default when unset.
func parseGroupSize(value string) (int, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return DefaultGroupDMMaxMembers, nil
	}
	size, err := strconv.Atoi(value)
	if err != nil || size < 3 || size > MaximumGroupDMMembers {
		return 0, fmt.Errorf("GROUP_DM_MAX_MEMBERS %q must be a number between 3 and %d", value, MaximumGroupDMMembers)
	}
	return size, nil
}

// parseSwitch reads a setting that is off unless it says "true".
func parseSwitch(name, value string) (bool, error) {
	switch strings.TrimSpace(value) {
	case "", "false":
		return false, nil
	case "true":
		return true, nil
	default:
		return false, fmt.Errorf("%s %q must be true or false", name, value)
	}
}

func parseLogLevel(value string) (slog.Level, error) {
	if strings.TrimSpace(value) == "" {
		return slog.LevelInfo, nil
	}
	var level slog.Level
	if err := level.UnmarshalText([]byte(value)); err != nil {
		return slog.LevelInfo, fmt.Errorf("LOG_LEVEL %q must be debug, info, warn or error", value)
	}
	return level, nil
}

// ValidateDomain accepts an empty domain (it can be set later) or a bare
// host name. A scheme, path or port is a common copy-paste mistake.
func ValidateDomain(domain string) error {
	if domain == "" {
		return nil
	}
	parsed, err := url.Parse("https://" + domain)
	if err != nil || parsed.Host != domain || parsed.Port() != "" || !strings.Contains(domain, ".") {
		return fmt.Errorf("DOMAIN %q must be a host name such as chat.example.com, without https:// or a port", domain)
	}
	return nil
}

func stringOrDefault(value string, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	return value
}
