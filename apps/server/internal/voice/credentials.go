package voice

import (
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // G505: coturn's shared-secret scheme is defined with HMAC-SHA1; see turnCredential
	"encoding/base64"
	"fmt"
	"strconv"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// credentialLifetime is how long a LiveKit token or TURN credential works.
// A call that lasts longer keeps going: LiveKit and TURN check credentials
// only when a connection starts, and the app asks again to reconnect.
const credentialLifetime = 6 * time.Hour

// Grants is what a LiveKit token lets its holder do in one room.
type Grants struct {
	Room     string
	Identity uuid.UUID
	// Publish lists the sources the user may send: "microphone", "camera",
	// "screen_share", "screen_share_audio". Empty means listen only.
	Publish []string
}

// liveKitVideoGrant is the "video" claim LiveKit reads (its token format).
type liveKitVideoGrant struct {
	Room              string   `json:"room"`
	RoomJoin          bool     `json:"roomJoin"`
	CanPublish        bool     `json:"canPublish"`
	CanSubscribe      bool     `json:"canSubscribe"`
	CanPublishData    bool     `json:"canPublishData"`
	CanPublishSources []string `json:"canPublishSources,omitempty"`
}

type liveKitClaims struct {
	jwt.RegisteredClaims
	Video liveKitVideoGrant `json:"video"`
}

// LiveKitToken signs an access token for one user in one room, with the
// key LiveKit was configured with (WriteMediaConfig).
func LiveKitToken(secrets MediaSecrets, grants Grants, now time.Time) (string, error) {
	claims := liveKitClaims{
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    secrets.LiveKitAPIKey,
			Subject:   grants.Identity.String(),
			NotBefore: jwt.NewNumericDate(now.Add(-time.Minute)),
			ExpiresAt: jwt.NewNumericDate(now.Add(credentialLifetime)),
		},
		Video: liveKitVideoGrant{
			Room: grants.Room, RoomJoin: true, CanSubscribe: true,
			CanPublish: len(grants.Publish) > 0, CanPublishSources: grants.Publish,
		},
	}
	token, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(secrets.LiveKitAPISecret))
	if err != nil {
		return "", fmt.Errorf("signing LiveKit token: %w", err)
	}
	return token, nil
}

// TURNCredential is a time-limited TURN username and password.
type TURNCredential struct {
	Username string
	Password string
}

// turnCredential follows coturn's shared-secret scheme (the "TURN REST
// API"): the username is the expiry time and the user, the password is
// base64(HMAC-SHA1(secret, username)). coturn checks both without storing
// anything, and the credential stops working at the expiry.
func turnCredential(secret string, userID uuid.UUID, now time.Time) TURNCredential {
	username := strconv.FormatInt(now.Add(credentialLifetime).Unix(), 10) + ":" + userID.String()
	mac := hmac.New(sha1.New, []byte(secret))
	_, _ = mac.Write([]byte(username)) // writing to a hash never fails
	return TURNCredential{Username: username, Password: base64.StdEncoding.EncodeToString(mac.Sum(nil))}
}
