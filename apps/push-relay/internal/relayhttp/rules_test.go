package relayhttp

import (
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// The rule in one line (spec §4.10): an instance can push only to devices
// that registered with it; every attempt to reach any other device fails.

func TestFederationExample(t *testing.T) {
	// @alice@home.com joins gaming@other.com. For a new message in gaming,
	// other.com passes the message to home.com, which pushes with its own
	// handle for Alice's phone.
	relay := newRelay(t, "")
	home, other := newInstance(t, "home.com"), newInstance(t, "other.com")
	relay.join(home)
	relay.join(other)
	alicePhone, _ := relay.device(home, "alice-apns-token")

	assert.Equal(t, []any{accepted}, relay.results(home, pushTo(alicePhone)))
	require.Len(t, relay.phone.received(), 1)
	assert.Equal(t, "alice-apns-token", relay.phone.received()[0].Token)

	// If other.com used that handle, its signature does not match
	// home.com's key and the relay rejects the push.
	assert.Equal(t, []any{rejected("handle_wrong_instance")}, relay.results(other, pushTo(alicePhone)))
	assert.Len(t, relay.phone.received(), 1, "nothing reached Alice's phone")
}

func TestWrongInstanceSignature(t *testing.T) {
	relay := newRelay(t, "")
	home, impostor := newInstance(t, "home.com"), newInstance(t, "home.com")
	relay.join(home)
	handle, _ := relay.device(home, "token")

	// The impostor names home.com's key but signs with its own.
	status, body := relay.call(http.MethodPost, "/v1/push", pushTo(handle), signedBy(instance{
		domain: home.domain, public: home.public, private: impostor.private,
	}))
	assert.Equal(t, http.StatusUnauthorized, status)
	assert.Equal(t, "signature_invalid", body["error"])

	status, body = relay.call(http.MethodPost, "/v1/push", pushTo(handle), signedBy(impostor))
	assert.Equal(t, http.StatusUnauthorized, status, "an unregistered key")
	assert.Equal(t, "instance_unknown", body["error"])

	status, body = relay.call(http.MethodPost, "/v1/push", pushTo(handle), func(request *http.Request) {
		signedBy(home)(request)
		request.Header.Set("Signature-Input", `nexus=("@method");created=1;keyid="!!";alg="ed25519"`)
	})
	assert.Equal(t, http.StatusUnauthorized, status)
	assert.Contains(t, []any{"signature_invalid", "instance_unknown"}, body["error"])

	status, body = relay.call(http.MethodPost, "/v1/push", pushTo(handle), nil)
	assert.Equal(t, http.StatusUnauthorized, status, "unsigned")
	assert.Equal(t, "unsigned", body["error"])
	assert.Empty(t, relay.phone.received())
}

func TestForgedHandle(t *testing.T) {
	relay := newRelay(t, "")
	home := newInstance(t, "home.com")
	relay.join(home)
	real, _ := relay.device(home, "token")
	forged := real[:len(real)-2] + "AA"
	if forged == real {
		forged = real[:len(real)-2] + "BB"
	}

	results := relay.results(home, pushTo(forged, "h_made-up", "", real))

	assert.Equal(t, []any{rejected("handle_unknown"), rejected("handle_unknown"), rejected("handle_unknown"), accepted}, results)
	assert.Len(t, relay.phone.received(), 1)
}

func TestDeletedHandle(t *testing.T) {
	relay := newRelay(t, "")
	home := newInstance(t, "home.com")
	relay.join(home)
	loggedOut, _ := relay.device(home, "phone-1")
	leftInstance, secret := relay.device(home, "phone-2")

	status, _ := relay.call(http.MethodDelete, "/v1/handles/"+loggedOut, nil, signedBy(home))
	require.Equal(t, http.StatusNoContent, status)
	status, _ = relay.call(http.MethodDelete, "/v1/handles/"+leftInstance, nil, bearer(secret))
	require.Equal(t, http.StatusNoContent, status)

	results := relay.results(home, pushTo(loggedOut, leftInstance))
	assert.Equal(t, []any{rejected("handle_unknown"), rejected("handle_unknown")}, results)
	assert.Empty(t, relay.phone.received())
}

func TestBlockedInstance(t *testing.T) {
	relay := newRelay(t, "")
	home := newInstance(t, "spam.example")
	relay.join(home)
	handle, _ := relay.device(home, "token")
	require.NoError(t, relay.registry.AddBlock(t.Context(), "domain", "spam.example", "Sent unwanted pushes"))

	results := relay.results(home, pushTo(handle))
	assert.Equal(t, []any{map[string]any{"accepted": false, "error": "instance_blocked", "reason": "Sent unwanted pushes"}}, results)
	assert.Empty(t, relay.phone.received())

	status, body := relay.call(http.MethodPost, "/v1/handles", map[string]any{
		"platform": "fcm", "push_token": "t", "instance_public_key": home.keyID(), "app_id": "chat.nexus.app",
	}, nil)
	assert.Equal(t, http.StatusForbidden, status)
	assert.Equal(t, "Sent unwanted pushes", body["reason"])
	status, body = relay.call(http.MethodPost, "/v1/instances", home.registration(), nil)
	assert.Equal(t, http.StatusForbidden, status)
	assert.Equal(t, "instance_blocked", body["error"])
}

func TestRateLimit(t *testing.T) {
	relay := newRelay(t, "")
	home := newInstance(t, "home.com")
	relay.join(home)
	busy, _ := relay.device(home, "busy")
	quiet, _ := relay.device(home, "quiet")
	handles := make([]string, 11)
	for index := range handles {
		handles[index] = busy
	}

	results := relay.results(home, pushTo(append(handles, quiet)...))

	limited := 0
	for _, result := range results[:11] {
		if result.(map[string]any)["error"] == "rate_limited" {
			limited++
			assert.InDelta(t, 2, result.(map[string]any)["retry_after"], 1)
		}
	}
	assert.Equal(t, 1, limited, "a burst of 10 per handle")
	assert.Equal(t, accepted, results[11], "another device is not affected")
}
