package relayconfig

import (
	"errors"
	"fmt"
	"strings"
)

// Platform names, as used in APP_IDS.
const (
	platformAPNs = "apns"
	platformFCM  = "fcm"
)

// readPlatforms reads APP_IDS and the credentials of each platform it
// names. A platform listed in APP_IDS must have its credentials, so the
// relay never hands out handles it cannot deliver to.
func readPlatforms(getenv Getenv, config *Config) []error {
	apps, problems := readApps(getenv("APP_IDS"))
	config.Apps = apps
	apns, err := readAPNs(getenv)
	if err != nil {
		problems = append(problems, err)
	}
	config.APNs = apns
	config.FCMServiceAccountFile = strings.TrimSpace(getenv("FCM_SERVICE_ACCOUNT_FILE"))
	if len(apps[platformAPNs]) > 0 && apns == nil && err == nil {
		problems = append(problems, errors.New("APP_IDS lists APNs apps, so APNS_KEY_FILE, APNS_KEY_ID and APNS_TEAM_ID are required"))
	}
	if len(apps[platformFCM]) > 0 && config.FCMServiceAccountFile == "" {
		problems = append(problems, errors.New("APP_IDS lists FCM apps, so FCM_SERVICE_ACCOUNT_FILE is required"))
	}
	return problems
}

// readApps parses APP_IDS: comma-separated platform:app-id pairs, for
// example "apns:chat.nexus.app,fcm:chat.nexus.app".
func readApps(value string) (map[string][]string, []error) {
	apps := map[string][]string{}
	var problems []error
	for entry := range strings.SplitSeq(value, ",") {
		entry = strings.TrimSpace(entry)
		if entry == "" {
			continue
		}
		platform, appID, found := strings.Cut(entry, ":")
		if !found || appID == "" || (platform != platformAPNs && platform != platformFCM) {
			problems = append(problems, fmt.Errorf("APP_IDS entry %q must be apns:<bundle id> or fcm:<package name>", entry))
			continue
		}
		apps[platform] = append(apps[platform], appID)
	}
	if len(apps) == 0 && len(problems) == 0 {
		problems = append(problems, errors.New("APP_IDS must list at least one app"))
	}
	return apps, problems
}

// readAPNs reads the APNs settings: all three of key file, key ID and team
// ID, or none.
func readAPNs(getenv Getenv) (*APNs, error) {
	apns := APNs{
		KeyFile: strings.TrimSpace(getenv("APNS_KEY_FILE")),
		KeyID:   strings.TrimSpace(getenv("APNS_KEY_ID")),
		TeamID:  strings.TrimSpace(getenv("APNS_TEAM_ID")),
	}
	switch environment := strings.TrimSpace(getenv("APNS_ENVIRONMENT")); environment {
	case "", "production":
	case "sandbox":
		apns.Sandbox = true
	default:
		return nil, fmt.Errorf("APNS_ENVIRONMENT %q must be production or sandbox", environment)
	}
	set := 0
	for _, value := range []string{apns.KeyFile, apns.KeyID, apns.TeamID} {
		if value != "" {
			set++
		}
	}
	switch set {
	case 0:
		return nil, nil
	case 3:
		return &apns, nil
	default:
		return nil, errors.New("APNS_KEY_FILE, APNS_KEY_ID and APNS_TEAM_ID must be set together")
	}
}
