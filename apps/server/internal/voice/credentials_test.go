package voice

import (
	"crypto/hmac"
	"crypto/sha1" //nolint:gosec // G505: checks coturn's HMAC-SHA1 scheme
	"encoding/base64"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

var credentialTime = time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

func TestLiveKitToken(t *testing.T) {
	user := uuid.MustParse("01950000-0000-7000-8000-000000000001")

	token, err := LiveKitToken(testSecrets, Grants{Room: "channel:x", Identity: user, Publish: []string{"microphone"}}, credentialTime)

	require.NoError(t, err)
	claims := &liveKitClaims{}
	parsed, err := jwt.ParseWithClaims(token, claims, func(*jwt.Token) (any, error) { return []byte(testSecrets.LiveKitAPISecret), nil },
		jwt.WithTimeFunc(func() time.Time { return credentialTime }), jwt.WithValidMethods([]string{"HS256"}))
	require.NoError(t, err)
	assert.True(t, parsed.Valid)
	assert.Equal(t, testSecrets.LiveKitAPIKey, claims.Issuer)
	assert.Equal(t, user.String(), claims.Subject)
	assert.True(t, credentialTime.Add(credentialLifetime).Equal(claims.ExpiresAt.Time))
	assert.Equal(t, liveKitVideoGrant{Room: "channel:x", RoomJoin: true, CanPublish: true, CanSubscribe: true, CanPublishSources: []string{"microphone"}}, claims.Video)
}

func TestLiveKitTokenListenOnly(t *testing.T) {
	token, err := LiveKitToken(testSecrets, Grants{Room: "r", Identity: uuid.New()}, credentialTime)

	require.NoError(t, err)
	claims := &liveKitClaims{}
	_, _, err = jwt.NewParser().ParseUnverified(token, claims)
	require.NoError(t, err)
	assert.False(t, claims.Video.CanPublish)
	assert.True(t, claims.Video.CanSubscribe)
}

func TestTURNCredential(t *testing.T) {
	user := uuid.New()

	credential := turnCredential("secret", user, credentialTime)

	expiry, rest, found := strings.Cut(credential.Username, ":")
	require.True(t, found)
	assert.Equal(t, strconv.FormatInt(credentialTime.Add(credentialLifetime).Unix(), 10), expiry)
	assert.Equal(t, user.String(), rest)
	mac := hmac.New(sha1.New, []byte("secret"))
	mac.Write([]byte(credential.Username))
	assert.Equal(t, base64.StdEncoding.EncodeToString(mac.Sum(nil)), credential.Password)
}

func TestRoomID(t *testing.T) {
	id := uuid.New()
	for _, kind := range []string{KindChannel, KindConversation} {
		parsed, ok := ParseRoomID(RoomID{Kind: kind, ID: id}.String())
		assert.True(t, ok)
		assert.Equal(t, RoomID{Kind: kind, ID: id}, parsed)
	}
	for _, bad := range []string{"", "channel", "channel:nope", "thread:" + id.String(), id.String()} {
		_, ok := ParseRoomID(bad)
		assert.False(t, ok, bad)
	}
}
