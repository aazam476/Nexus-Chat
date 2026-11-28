package instances

import (
	"context"
	"crypto/ed25519"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/aazam476/nexus-chat/apps/push-relay/internal/clock"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/relaydbtest"
)

var now = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

// publishedKeys is a fake KeyFetcher: domain → the key its well-known lists.
type publishedKeys map[string][]byte

func (keys publishedKeys) PushKey(_ context.Context, domain string) ([]byte, error) {
	key, found := keys[domain]
	if !found {
		return nil, errors.New("HTTP 404")
	}
	return key, nil
}

type signer struct {
	public  ed25519.PublicKey
	private ed25519.PrivateKey
}

func newSigner(t *testing.T) signer {
	t.Helper()
	public, private, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)
	return signer{public, private}
}

func (key signer) register(domain string) Registration {
	timestamp := now.Unix()
	return Registration{
		Domain: domain, PublicKey: key.public, Timestamp: timestamp,
		Proof: ed25519.Sign(key.private, RegistrationMessage(domain, key.public, timestamp)),
	}
}

func newRegistry(t *testing.T, keys publishedKeys) *Registry {
	t.Helper()
	return NewRegistry(relaydbtest.NewMigratedPool(t), keys, clock.Fixed{Time: now})
}
