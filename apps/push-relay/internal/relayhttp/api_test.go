package relayhttp

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestHealth(t *testing.T) {
	relay := newRelay(t, "")

	status, body := relay.call(http.MethodGet, "/healthz", nil, nil)

	assert.Equal(t, http.StatusOK, status)
	assert.Equal(t, "ok", body["status"])
}

func TestInstanceRegistration(t *testing.T) {
	relay := newRelay(t, "")
	home := newInstance(t, "home.com")
	relay.join(home)

	tests := map[string]struct {
		change func(map[string]any)
		status int
		code   string
	}{
		"bad base64":      {func(body map[string]any) { body["proof"] = "!!" }, http.StatusBadRequest, "invalid_request"},
		"bad domain":      {func(body map[string]any) { body["domain"] = "localhost" }, http.StatusBadRequest, "domain_invalid"},
		"forged proof":    {func(body map[string]any) { body["proof"] = "AAAA" }, http.StatusBadRequest, "proof_invalid"},
		"stale proof":     {func(body map[string]any) { body["timestamp"] = 1 }, http.StatusBadRequest, "proof_stale"},
		"key for another": {func(body map[string]any) { body["domain"] = "elsewhere.com" }, http.StatusBadRequest, "proof_invalid"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			body := home.registration()
			test.change(body)
			status, reply := relay.call(http.MethodPost, "/v1/instances", body, nil)
			assert.Equal(t, test.status, status)
			assert.Equal(t, test.code, reply["error"])
		})
	}

	unpublished := newInstance(t, "unpublished.com")
	status, reply := relay.call(http.MethodPost, "/v1/instances", unpublished.registration(), nil)
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Equal(t, "key_not_published", reply["error"])

	copycat := instance{domain: "copy.com", public: home.public, private: home.private}
	relay.wellKnown.keys["copy.com"] = home.public
	status, reply = relay.call(http.MethodPost, "/v1/instances", copycat.registration(), nil)
	assert.Equal(t, http.StatusConflict, status)
	assert.Equal(t, "key_in_use", reply["error"])
}

func TestRegistrationIsLimitedPerAddress(t *testing.T) {
	relay := newRelay(t, "X-Forwarded-For")
	from := func(address string) func(*http.Request) {
		return func(request *http.Request) { request.Header.Set("X-Forwarded-For", "203.0.113.9, "+address) }
	}
	home := newInstance(t, "home.com")
	relay.join(home)
	body := map[string]any{"platform": "fcm", "push_token": "t", "instance_public_key": home.keyID(), "app_id": "chat.nexus.app"}

	for range 10 {
		status, _ := relay.call(http.MethodPost, "/v1/handles", body, from("198.51.100.1"))
		require.Equal(t, http.StatusCreated, status)
	}
	status, reply := relay.call(http.MethodPost, "/v1/handles", body, from("198.51.100.1"))
	assert.Equal(t, http.StatusTooManyRequests, status)
	assert.Equal(t, "rate_limited", reply["error"])
	assert.Equal(t, "360", reply["retry-after-header"], "10 an hour is one every 6 minutes")
	status, _ = relay.call(http.MethodPost, "/v1/handles", body, from("198.51.100.2"))
	assert.Equal(t, http.StatusCreated, status, "another address has its own limit")

	for range 10 {
		relay.call(http.MethodPost, "/v1/instances", home.registration(), from("198.51.100.3"))
	}
	status, _ = relay.call(http.MethodPost, "/v1/instances", home.registration(), from("198.51.100.3"))
	assert.Equal(t, http.StatusTooManyRequests, status)
}

func TestHandleLifecycle(t *testing.T) {
	relay := newRelay(t, "")
	home, other := newInstance(t, "home.com"), newInstance(t, "other.com")
	relay.join(home)
	relay.join(other)
	handle, secret := relay.device(home, "old-token")

	status, _ := relay.call(http.MethodPut, "/v1/handles/"+handle, map[string]any{"push_token": "new-token"}, bearer("s_wrong"))
	assert.Equal(t, http.StatusNotFound, status)
	status, reply := relay.call(http.MethodPut, "/v1/handles/"+handle, map[string]any{"push_token": ""}, bearer(secret))
	assert.Equal(t, http.StatusBadRequest, status)
	assert.Equal(t, "token_invalid", reply["error"])
	status, _ = relay.call(http.MethodPut, "/v1/handles/"+handle, map[string]any{"push_token": "new-token"}, bearer(secret))
	require.Equal(t, http.StatusNoContent, status)
	relay.results(home, pushTo(handle))
	assert.Equal(t, "new-token", relay.phone.received()[0].Token)

	status, reply = relay.call(http.MethodDelete, "/v1/handles/"+handle, nil, nil)
	assert.Equal(t, http.StatusUnauthorized, status)
	assert.Equal(t, "unsigned", reply["error"])
	status, _ = relay.call(http.MethodDelete, "/v1/handles/"+handle, nil, signedBy(other))
	assert.Equal(t, http.StatusNotFound, status, "another instance cannot delete it")
	status, _ = relay.call(http.MethodDelete, "/v1/handles/"+handle, nil, signedBy(home))
	assert.Equal(t, http.StatusNoContent, status)
}

func TestCreateHandleRefusals(t *testing.T) {
	relay := newRelay(t, "")
	home := newInstance(t, "home.com")
	relay.join(home)
	tests := map[string]struct {
		body   map[string]any
		status int
		code   string
	}{
		"bad key":          {map[string]any{"platform": "fcm", "push_token": "t", "instance_public_key": "!!", "app_id": "chat.nexus.app"}, http.StatusBadRequest, "invalid_request"},
		"unknown instance": {map[string]any{"platform": "fcm", "push_token": "t", "instance_public_key": "AAAA", "app_id": "chat.nexus.app"}, http.StatusNotFound, "instance_unknown"},
		"unknown app":      {map[string]any{"platform": "fcm", "push_token": "t", "instance_public_key": home.keyID(), "app_id": "clone"}, http.StatusBadRequest, "app_unknown"},
		"empty token":      {map[string]any{"platform": "fcm", "push_token": "", "instance_public_key": home.keyID(), "app_id": "chat.nexus.app"}, http.StatusBadRequest, "token_invalid"},
	}
	for name, test := range tests {
		t.Run(name, func(t *testing.T) {
			status, reply := relay.call(http.MethodPost, "/v1/handles", test.body, nil)
			assert.Equal(t, test.status, status)
			assert.Equal(t, test.code, reply["error"])
		})
	}
}

func TestMalformedBatchesAreRefused(t *testing.T) {
	relay := newRelay(t, "")
	home := newInstance(t, "home.com")
	relay.join(home)
	handle, _ := relay.device(home, "token")
	tooMany := make([]string, 501)
	for index := range tooMany {
		tooMany[index] = handle
	}
	badPayload := map[string]any{"pushes": []map[string]any{{"handle": handle, "payload": "!!"}}}

	for _, batch := range []map[string]any{pushTo(tooMany...), badPayload} {
		status, reply := relay.call(http.MethodPost, "/v1/push", batch, signedBy(home))
		assert.Equal(t, http.StatusBadRequest, status)
		assert.Equal(t, "invalid_request", reply["error"])
	}

	status, reply := relay.call(http.MethodPost, "/v1/push", map[string]any{"pushes": []map[string]any{{
		"handle": handle, "payload": strings.Repeat("A", 4104), "priority": "normal", "ttl_seconds": 60, "collapse_id": "c",
	}}}, signedBy(home))
	require.Equal(t, http.StatusOK, status, reply)
	assert.Equal(t, []any{rejected("payload_too_large")}, reply["results"])

	request, err := http.NewRequestWithContext(t.Context(), http.MethodPost, relay.server.URL+"/v1/instances", bytes.NewReader([]byte("{")))
	require.NoError(t, err)
	request.Header.Set("Content-Type", "application/json")
	reply2, err := relay.server.Client().Do(request)
	require.NoError(t, err)
	_ = reply2.Body.Close()
	assert.Equal(t, http.StatusBadRequest, reply2.StatusCode)
}

func TestNormalPriorityAndTTLReachThePlatform(t *testing.T) {
	relay := newRelay(t, "")
	home := newInstance(t, "home.com")
	relay.join(home)
	handle, _ := relay.device(home, "token")

	relay.results(home, map[string]any{"pushes": []map[string]any{{
		"handle": handle, "payload": "AQID", "priority": "normal", "ttl_seconds": 60, "collapse_id": "c_9",
	}}})

	message := relay.phone.received()[0]
	assert.False(t, message.High)
	assert.Equal(t, "c_9", message.CollapseID)
	assert.Equal(t, []byte{1, 2, 3}, message.Payload)
}

func TestDatabaseFailuresAreInternalErrors(t *testing.T) {
	relay := newRelay(t, "")
	home := newInstance(t, "home.com")
	relay.join(home)
	relay.pool.Close()

	status, reply := relay.call(http.MethodPost, "/v1/instances", home.registration(), nil)
	assert.Equal(t, http.StatusInternalServerError, status)
	assert.Equal(t, "internal", reply["error"])
	status, _ = relay.call(http.MethodPost, "/v1/push", pushTo("h_x"), signedBy(home))
	assert.Equal(t, http.StatusInternalServerError, status, "the signer cannot be looked up")
	for _, call := range []func() int{
		func() int {
			status, _ := relay.call(http.MethodPost, "/v1/handles", map[string]any{"platform": "fcm", "push_token": "t", "instance_public_key": home.keyID(), "app_id": "chat.nexus.app"}, nil)
			return status
		},
		func() int {
			status, _ := relay.call(http.MethodPut, "/v1/handles/h_"+strings.Repeat("A", 43), map[string]any{"push_token": "t"}, bearer("s_x"))
			return status
		},
		func() int {
			status, _ := relay.call(http.MethodDelete, "/v1/handles/h_"+strings.Repeat("A", 43), nil, bearer("s_x"))
			return status
		},
	} {
		assert.Equal(t, http.StatusInternalServerError, call())
	}
}
