package contract

import (
	"encoding/base64"
	"net/http"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
)

func TestTheDiscoveryDocumentPublishesThePushKeys(t *testing.T) {
	server := setUpInstanceWithDomain(t)

	discovery := server.call(t, http.MethodGet, "/.well-known/nexus-chat", "", http.StatusOK)

	assert.Contains(t, string(discovery), `"push_key":"`)
	assert.Contains(t, string(discovery), `"vapid_key":"`)
}

func TestDevicesRegisterForPushes(t *testing.T) {
	server := setUpInstance(t)
	phone := server.login(t, "Phone")

	config := server.authorizedCall(t, phone.Token, http.MethodGet, "/api/v1/push/config", http.StatusOK)
	assert.Contains(t, string(config), `"mode":"official"`)
	assert.NotContains(t, string(config), "relayUrl", "no relay is configured in this test instance")

	key := append([]byte{0x04}, make([]byte, 64)...)
	subscription := `{"kind":"webpush","endpoint":"https://push.example/sub","p256dh":"` +
		base64.RawURLEncoding.EncodeToString(key) + `","auth":"` + base64.RawURLEncoding.EncodeToString(make([]byte, 16)) + `"}`
	put := func(body string, status int) []byte {
		return server.authorizedCallWithBody(t, phone.Token, requestSpec{method: http.MethodPut, path: "/api/v1/push/registration", body: body}, status)
	}
	put(subscription, http.StatusNoContent)
	assert.Contains(t, string(put(`{"kind":"relay","handle":"h_x"}`, http.StatusConflict)), `"code":"push_unavailable"`)
	assert.Contains(t, string(put(`{"kind":"webpush","endpoint":"http://push.example"}`, http.StatusUnprocessableEntity)), `"code":"invalid"`)
	server.authorizedCall(t, phone.Token, http.MethodDelete, "/api/v1/push/registration", http.StatusNoContent)
}

func TestNotificationSettingsRoundTrip(t *testing.T) {
	server := setUpInstance(t)
	phone := server.login(t, "Phone")
	scope := "/api/v1/notifications/scopes/server/" + uuid.NewString()

	server.authorizedCallWithBody(t, phone.Token, requestSpec{method: http.MethodPut, path: "/api/v1/notifications/preferences", body: `{"dnd":true,"showPreview":false}`}, http.StatusNoContent)
	preferences := server.authorizedCall(t, phone.Token, http.MethodGet, "/api/v1/notifications/preferences", http.StatusOK)
	assert.JSONEq(t, `{"dnd":true,"showPreview":false}`, string(preferences))

	server.authorizedCallWithBody(t, phone.Token, requestSpec{method: http.MethodPut, path: scope, body: `{"level":"mentions","mutedUntil":"2030-01-01T00:00:00Z"}`}, http.StatusNoContent)
	scopes := server.authorizedCall(t, phone.Token, http.MethodGet, "/api/v1/notifications/scopes", http.StatusOK)
	assert.Contains(t, string(scopes), `"level":"mentions"`)
	server.authorizedCall(t, phone.Token, http.MethodDelete, scope, http.StatusNoContent)
	scopes = server.authorizedCall(t, phone.Token, http.MethodGet, "/api/v1/notifications/scopes", http.StatusOK)
	assert.JSONEq(t, `{"scopes":[]}`, string(scopes))
}

func TestAdminsChooseThePushMode(t *testing.T) {
	server := setUpInstance(t)
	admin := server.login(t, "Laptop")

	settings := server.authorizedCall(t, admin.Token, http.MethodGet, "/api/v1/admin/push", http.StatusOK)
	assert.Contains(t, string(settings), `"state":"not_configured"`)
	server.authorizedCallWithBody(t, admin.Token, requestSpec{method: http.MethodPut, path: "/api/v1/admin/push", body: `{"mode":"self_hosted"}`}, http.StatusNoContent)
	settings = server.authorizedCall(t, admin.Token, http.MethodGet, "/api/v1/admin/push", http.StatusOK)
	assert.True(t, strings.Contains(string(settings), `"mode":"self_hosted"`) && strings.Contains(string(settings), `"state":"not_used"`), string(settings))
}
