package instances

import (
	"crypto/ed25519"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRegistrationMessageIsFixed(t *testing.T) {
	key := make([]byte, 32)
	key[0] = 0xff

	message := RegistrationMessage("home.example", key, 1798459200)

	assert.Equal(t, "nexus-chat-relay-register\nhome.example\n_wAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA\n1798459200", string(message))
	assert.Equal(t, "_wAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA", KeyID(key))
}

func TestCheckDomain(t *testing.T) {
	valid := []string{"home.example", "chat.home.example", "home.example:8443", "xn--bcher-kva.example"}
	invalid := []string{
		"", "localhost", "Home.example", "home.example/path", "user@home.example", "127.0.0.1",
		"[::1]:443", "home.example:0", "home.example:99999", "home.example:", "home example", "home.example?x",
		string(make([]byte, 254)),
	}
	for _, domain := range valid {
		require.NoError(t, checkDomain(domain), domain)
	}
	for _, domain := range invalid {
		assert.ErrorIs(t, checkDomain(domain), ErrDomainInvalid, domain)
	}
}

func TestCheckProof(t *testing.T) {
	key := newSigner(t)
	registration := key.register("home.example")
	assert.NoError(t, checkProof(registration, now))
	assert.NoError(t, checkProof(registration, now.Add(ProofWindow)), "edge of the window")

	require.ErrorIs(t, checkProof(registration, now.Add(ProofWindow+time.Second)), ErrProofStale)
	require.ErrorIs(t, checkProof(registration, now.Add(-ProofWindow-time.Second)), ErrProofStale)

	otherDomain := registration
	otherDomain.Domain = "other.example"
	require.ErrorIs(t, checkProof(otherDomain, now), ErrProofInvalid)

	otherKey := registration
	otherKey.PublicKey = newSigner(t).public
	require.ErrorIs(t, checkProof(otherKey, now), ErrProofInvalid, "signed by a key other than the one registered")

	shortKey := registration
	shortKey.PublicKey = registration.PublicKey[:ed25519.PublicKeySize-1]
	assert.ErrorIs(t, checkProof(shortKey, now), ErrKeyInvalid)
}
