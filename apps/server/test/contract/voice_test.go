package contract

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestVoiceChannelsCallsAndSettings(t *testing.T) {
	server := setUpInstance(t)
	admin := server.login(t, "Laptop")
	bob := server.newUser(t, admin.Token, "bob")
	carol := server.newUser(t, admin.Token, "carol")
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
	var lounge, text string
	for _, channel := range details.Channels {
		switch channel.Kind {
		case "voice":
			lounge = "channel:" + channel.ID
		case "text":
			text = "channel:" + channel.ID
		}
	}
	carolConn := server.identified(t, carol.Token)

	// No coturn runs in tests, so every call goes through LiveKit.
	joined := call(bob.Token, http.MethodPost, "/api/v1/voice/join", `{"room": "`+lounge+`"}`, http.StatusOK)
	var session struct {
		Room struct {
			Transport    string `json:"transport"`
			Participants []any  `json:"participants"`
		} `json:"room"`
		LiveKit struct {
			Path  string `json:"path"`
			Token string `json:"token"`
		} `json:"liveKit"`
	}
	require.NoError(t, json.Unmarshal(joined, &session))
	assert.Equal(t, "sfu", session.Room.Transport)
	assert.Equal(t, "/livekit", session.LiveKit.Path)
	assert.NotEmpty(t, session.LiveKit.Token)
	assert.Contains(t, string(readFrameOfType(t, carolConn, "voice_state").Data), bob.ID)
	call(bob.Token, http.MethodPost, "/api/v1/voice/join", `{"room": "`+text+`"}`, http.StatusNotFound)
	call(bob.Token, http.MethodPost, "/api/v1/voice/join", `{"room": "lounge"}`, http.StatusBadRequest)

	state := call(bob.Token, http.MethodPut, "/api/v1/voice/state", `{"mute": true, "deaf": false, "video": true, "screen": false}`, http.StatusOK)
	assert.Contains(t, string(state), `"selfMute":true`)
	room := call(carol.Token, http.MethodGet, "/api/v1/voice/rooms/"+lounge, "", http.StatusOK)
	assert.Contains(t, string(room), `"video":true`)
	assert.Contains(t, string(call(carol.Token, http.MethodGet, base+"/voice", "", http.StatusOK)), bob.ID)
	call(admin.Token, http.MethodGet, base+"/voice", "", http.StatusNotFound)
	call(bob.Token, http.MethodPost, "/api/v1/voice/rejoin", "", http.StatusOK)

	// Carol may not server-mute; Bob owns the server and may.
	call(carol.Token, http.MethodPatch, base+"/voice/members/"+bob.ID, `{"serverMute": true}`, http.StatusForbidden)
	muted := call(bob.Token, http.MethodPatch, base+"/voice/members/"+bob.ID, `{"serverMute": true}`, http.StatusOK)
	assert.Contains(t, string(muted), `"serverMute":true`)
	call(bob.Token, http.MethodPatch, base+"/voice/members/"+carol.ID, `{"serverMute": true}`, http.StatusConflict)

	call(bob.Token, http.MethodPost, "/api/v1/voice/leave", "", http.StatusNoContent)
	call(bob.Token, http.MethodPost, "/api/v1/voice/rejoin", "", http.StatusConflict)
	call(bob.Token, http.MethodPut, "/api/v1/voice/state", `{"mute": false, "deaf": false, "video": false, "screen": false}`, http.StatusConflict)

	// The admin's voice settings.
	settings := call(admin.Token, http.MethodGet, "/api/v1/admin/voice", "", http.StatusOK)
	assert.JSONEq(t, `{"mode": "auto", "p2pCap": 6, "turnHealthy": false}`, string(settings))
	call(admin.Token, http.MethodPut, "/api/v1/admin/voice", `{"mode": "p2p", "p2pCap": 4}`, http.StatusNoContent)
	call(admin.Token, http.MethodPut, "/api/v1/admin/voice", `{"mode": "p2p", "p2pCap": 12}`, http.StatusBadRequest)
	call(bob.Token, http.MethodGet, "/api/v1/admin/voice", "", http.StatusForbidden)
	assert.Contains(t, string(call(admin.Token, http.MethodGet, "/api/v1/admin/voice", "", http.StatusOK)), `"p2pCap":4`)
}
