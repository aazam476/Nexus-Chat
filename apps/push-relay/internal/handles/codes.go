package handles

import (
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"strings"
)

// Prefixes make handles and secrets recognizable in configuration and bug
// reports, and stop one from being pasted where the other belongs.
const (
	handlePrefix = "h_"
	secretPrefix = "s_"
)

// codeBytes is the random part of a handle or secret: 256 bits, so neither
// can be guessed.
const codeBytes = 32

// newCode returns prefix followed by 256 random bits in base64url.
func newCode(prefix string) string {
	random := make([]byte, codeBytes)
	_, _ = rand.Read(random) // crypto/rand.Read never fails (Go 1.24+)
	return prefix + base64.RawURLEncoding.EncodeToString(random)
}

// hashCode returns the SHA-256 of a handle or secret, or nil if the value
// is not shaped like one. Only hashes are stored: a handle has 256 random
// bits, so a plain hash is enough to make a leaked database useless.
func hashCode(prefix string, code string) []byte {
	random, found := strings.CutPrefix(code, prefix)
	if !found {
		return nil
	}
	decoded, err := base64.RawURLEncoding.DecodeString(random)
	if err != nil || len(decoded) != codeBytes {
		return nil
	}
	sum := sha256.Sum256([]byte(code))
	return sum[:]
}

// sameHash compares two hashes in constant time.
func sameHash(first []byte, second []byte) bool {
	return len(first) == sha256.Size && subtle.ConstantTimeCompare(first, second) == 1
}

// tokenHash identifies a push token without storing it in the clear, so
// duplicates and tokens Apple or Google reject can be found.
func tokenHash(platform string, token string) []byte {
	sum := sha256.Sum256([]byte(platform + "\n" + token))
	return sum[:]
}

// sealContext binds a sealed token to its handle, so a sealed value moved to
// another row fails to open.
func sealContext(handleHash []byte) string {
	return "push token\n" + hex.EncodeToString(handleHash)
}
