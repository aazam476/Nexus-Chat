package push

import (
	"encoding/base64"
	"strconv"
	"strings"
)

// RegistrationMessage is what the instance signs to register with the
// relay (docs/push-notifications.md §2.1): four lines joined with "\n",
//
//	nexus-chat-relay-register, the domain, the key (unpadded base64url),
//	the Unix time in seconds.
//
// It must match the relay's instances.RegistrationMessage byte for byte;
// both packages test the same example.
func RegistrationMessage(domain string, publicKey []byte, timestamp int64) []byte {
	return []byte(strings.Join([]string{
		"nexus-chat-relay-register", domain,
		base64.RawURLEncoding.EncodeToString(publicKey), strconv.FormatInt(timestamp, 10),
	}, "\n"))
}
