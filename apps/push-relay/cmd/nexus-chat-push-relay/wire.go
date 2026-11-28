package main

import (
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/aazam476/nexus-chat/apps/push-relay/internal/apns"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/clock"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/delivery"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/fcm"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/handles"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/relayconfig"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/tokenbox"
)

// platformTimeout bounds one call to APNs or FCM.
const platformTimeout = 15 * time.Second

// buildSenders creates a sender for each configured platform.
func buildSenders(config relayconfig.Config, clock clock.Clock) (map[string]delivery.Sender, error) {
	client := &http.Client{Timeout: platformTimeout}
	senders := map[string]delivery.Sender{}
	if config.APNs != nil {
		sender, err := newAPNs(*config.APNs, client, clock)
		if err != nil {
			return nil, err
		}
		senders[handles.PlatformAPNs] = sender
	}
	if config.FCMServiceAccountFile != "" {
		account, err := os.ReadFile(config.FCMServiceAccountFile) //nolint:gosec // operator's configuration
		if err != nil {
			return nil, fmt.Errorf("reading FCM_SERVICE_ACCOUNT_FILE: %w", err)
		}
		sender, err := fcm.New(account, fcm.ProductionURL, client, clock)
		if err != nil {
			return nil, err
		}
		senders[handles.PlatformFCM] = sender
	}
	return senders, nil
}

func newAPNs(config relayconfig.APNs, client *http.Client, clock clock.Clock) (*apns.Sender, error) {
	key, err := os.ReadFile(config.KeyFile) //nolint:gosec // operator's configuration
	if err != nil {
		return nil, fmt.Errorf("reading APNS_KEY_FILE: %w", err)
	}
	baseURL := apns.ProductionURL
	if config.Sandbox {
		baseURL = apns.SandboxURL
	}
	return apns.New(apns.Config{KeyPEM: key, KeyID: config.KeyID, TeamID: config.TeamID, BaseURL: baseURL}, client, clock)
}

// loadTokenBox reads the base64 AES-256 key that encrypts push tokens.
func loadTokenBox(path string) (*tokenbox.Box, error) {
	// The path comes from the operator's own configuration.
	contents, err := os.ReadFile(path) //nolint:gosec // see above
	if err != nil {
		return nil, fmt.Errorf("reading TOKEN_KEY_FILE: %w", err)
	}
	key, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(contents)))
	if err != nil {
		return nil, fmt.Errorf("TOKEN_KEY_FILE must hold a base64 key (openssl rand -base64 32): %w", err)
	}
	return tokenbox.New(key)
}
