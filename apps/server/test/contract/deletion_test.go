package contract

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestAccountDeletionWaitsForOwnedServersAndCanBeCancelled(t *testing.T) {
	server := setUpInstance(t)
	admin := server.login(t, "Laptop")
	bob := server.newUser(t, admin.Token, "bob")
	carol := server.newUser(t, admin.Token, "carol")
	dave := server.newUser(t, admin.Token, "dave")
	call := func(token string, method string, path string, body string, status int) []byte {
		return server.authorizedCallWithBody(t, token, requestSpec{method: method, path: path, body: body}, status)
	}
	var details serverDetails
	require.NoError(t, json.Unmarshal(call(bob.Token, http.MethodPost, "/api/v1/servers", `{"name": "Band"}`, http.StatusCreated), &details))
	base := "/api/v1/servers/" + details.Server.ID
	var invite struct {
		Code string `json:"code"`
	}
	require.NoError(t, json.Unmarshal(call(bob.Token, http.MethodPost, base+"/invites", `{}`, http.StatusCreated), &invite))
	call(carol.Token, http.MethodPost, "/api/v1/invites/"+invite.Code+"/join", "", http.StatusOK)

	call(bob.Token, http.MethodGet, "/api/v1/users/me/deletion", "", http.StatusNotFound)
	refused := call(bob.Token, http.MethodPost, "/api/v1/users/me/deletion", "", http.StatusConflict)
	assert.Contains(t, string(refused), `"owns_servers"`)
	assert.Contains(t, string(refused), `"name":"Band"`)
	call(admin.Token, http.MethodPost, "/api/v1/users/me/deletion", "", http.StatusConflict) // the only admin

	call(carol.Token, http.MethodPut, base+"/owner", `{"userId": "`+bob.ID+`"}`, http.StatusForbidden)
	call(bob.Token, http.MethodPut, base+"/owner", `{"userId": "`+bob.ID+`"}`, http.StatusUnprocessableEntity)
	call(bob.Token, http.MethodPut, base+"/owner", `{"userId": "`+dave.ID+`"}`, http.StatusNotFound)
	call(bob.Token, http.MethodPut, base+"/owner", `{"userId": "`+carol.ID+`"}`, http.StatusNoContent)
	assert.Contains(t, string(call(carol.Token, http.MethodGet, base, "", http.StatusOK)), `"ownerId":"`+carol.ID+`"`)

	scheduled := call(bob.Token, http.MethodPost, "/api/v1/users/me/deletion", "", http.StatusOK)
	assert.Contains(t, string(scheduled), `"deleteAfter"`)
	assert.JSONEq(t, string(scheduled), string(call(bob.Token, http.MethodGet, "/api/v1/users/me/deletion", "", http.StatusOK)))
	call(carol.Token, http.MethodPut, base+"/owner", `{"userId": "`+bob.ID+`"}`, http.StatusUnprocessableEntity) // bob is leaving
	call(bob.Token, http.MethodDelete, "/api/v1/users/me/deletion", "", http.StatusNoContent)
	call(bob.Token, http.MethodDelete, "/api/v1/users/me/deletion", "", http.StatusNotFound)
}
