package apns

import (
	"crypto/ecdsa"
	"crypto/x509"
	"encoding/pem"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"

	"github.com/aazam476/nexus-chat/apps/push-relay/internal/clock"
)

// tokenLifetime is how long a provider token is reused. Apple rejects
// tokens older than an hour and throttles ones refreshed more often than
// every 20 minutes.
const tokenLifetime = 40 * time.Minute

// providerTokens signs and caches the ES256 provider token.
type providerTokens struct {
	key      *ecdsa.PrivateKey
	keyID    string
	teamID   string
	clock    clock.Clock
	mutex    sync.Mutex
	token    string
	issuedAt time.Time
}

func newProviderTokens(config Config, clock clock.Clock) (*providerTokens, error) {
	block, _ := pem.Decode(config.KeyPEM)
	if block == nil {
		return nil, errors.New("the APNs key is not a PEM file")
	}
	parsed, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		return nil, fmt.Errorf("reading the APNs key: %w", err)
	}
	key, isECDSA := parsed.(*ecdsa.PrivateKey)
	if !isECDSA {
		return nil, errors.New("the APNs key must be a P-256 key (.p8 from Apple)")
	}
	if config.KeyID == "" || config.TeamID == "" {
		return nil, errors.New("the APNs key ID and team ID are required")
	}
	return &providerTokens{key: key, keyID: config.KeyID, teamID: config.TeamID, clock: clock}, nil
}

// current returns a valid provider token, signing a new one when the cached
// one is too old.
func (tokens *providerTokens) current() (string, error) {
	now := tokens.clock.Now()
	tokens.mutex.Lock()
	defer tokens.mutex.Unlock()
	if tokens.token != "" && now.Sub(tokens.issuedAt) < tokenLifetime {
		return tokens.token, nil
	}
	claims := jwt.MapClaims{"iss": tokens.teamID, "iat": now.Unix()}
	unsigned := jwt.NewWithClaims(jwt.SigningMethodES256, claims)
	unsigned.Header["kid"] = tokens.keyID
	signed, err := unsigned.SignedString(tokens.key)
	if err != nil {
		return "", fmt.Errorf("signing APNs provider token: %w", err)
	}
	tokens.token, tokens.issuedAt = signed, now
	return signed, nil
}
