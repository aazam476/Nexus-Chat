package config

import (
	"fmt"
	"net"
	"net/url"
	"strings"
)

// Where the media servers are on the Compose network by default.
const (
	DefaultLiveKitURL  = "http://livekit:7880"
	DefaultTURNAddress = "coturn:3479"
)

// readMediaAddresses reads LIVEKIT_URL and TURN_ADDRESS. Self-hosters only
// set them when they run LiveKit or coturn somewhere other than the
// bundled Compose services.
func readMediaAddresses(getenv Getenv, config *Config) error {
	var problems []string
	raw := stringOrDefault(getenv("LIVEKIT_URL"), DefaultLiveKitURL)
	liveKit, err := url.Parse(raw)
	if err != nil || (liveKit.Scheme != "http" && liveKit.Scheme != "https") || liveKit.Host == "" || strings.Trim(liveKit.Path, "/") != "" {
		problems = append(problems, fmt.Sprintf("LIVEKIT_URL %q must be an http:// or https:// origin such as %s", raw, DefaultLiveKitURL))
	}
	config.LiveKitURL = liveKit
	address := stringOrDefault(getenv("TURN_ADDRESS"), DefaultTURNAddress)
	if host, port, err := net.SplitHostPort(address); err != nil || host == "" || port == "" {
		problems = append(problems, fmt.Sprintf("TURN_ADDRESS %q must be host:port such as %s", address, DefaultTURNAddress))
	}
	config.TURNAddress = address
	if len(problems) > 0 {
		return fmt.Errorf("%s", strings.Join(problems, "; "))
	}
	return nil
}
