package federationapi

import (
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/aazam476/nexus-chat/apps/server/internal/federation"
)

// FuzzActRequests sends act requests with arbitrary methods, paths and
// devices: the handler must never panic, and what reaches this instance's
// API must be an API method on an /api/v1 path outside the gateway,
// served as the remote account.
func FuzzActRequests(f *testing.F) {
	device := uuid.New().String()
	f.Add("POST", "/api/v1/servers/1/channels?x=1", device, "application/json", `{"name":"general"}`)
	f.Add("GET", "/api/v1/../admin", device, "", "")
	f.Add("GET", "/api/v1/gateway", device, "", "")
	f.Add("DELETE", "/api/v1/servers/%2e%2e/x", "not-a-uuid", "", "")
	f.Add("CONNECT", "//other.example/api/v1/x", device, "", "")
	f.Fuzz(func(t *testing.T, method, path, deviceID, contentType, body string) {
		remote := &accounts{id: uuid.New()}
		handler, api := actHandler(federation.Caller{Domain: "home.example", Actor: "ada"}, remote)
		recorder := act(handler, url.Values{
			actMethod: {method}, actPath: {path}, actDevice: {deviceID}, actContentType: {contentType},
		}, body)
		if api.request == nil {
			if recorder.Code < 400 {
				t.Fatalf("refused act answered %d", recorder.Code)
			}
			return
		}
		inner := api.request.URL.Path
		if !actMethodAllowed(api.request.Method) || !strings.HasPrefix(inner, "/api/v1/") ||
			strings.HasPrefix(inner, "/api/v1/gateway") || strings.Contains(inner, "..") {
			t.Fatalf("served %s %q", api.request.Method, inner)
		}
		if api.remote.UserID != remote.id {
			t.Fatalf("served as %v, not the remote account", api.remote.UserID)
		}
	})
}

// FuzzEventBatches posts arbitrary bodies as another instance's events:
// the handler must never panic, and only valid events of a type, for
// users who follow that instance, reach devices.
func FuzzEventBatches(f *testing.F) {
	f.Add(`{"events":[{"id":1,"users":["ada","grace"],"type":"server_update","data":{"serverId":"x"}}]}`)
	f.Add(`{"events":[{"users":["ada"],"type":"","data":{}}]}`)
	f.Add(`{"events":[{"users":["ada"],"type":"x","data":`)
	f.Add(`{"events":null}`)
	f.Add(`[]`)
	f.Fuzz(func(t *testing.T, body string) {
		handler, followers, hub := eventsHandler(federation.Caller{Domain: "other.example"})
		status := postEvents(handler, body)
		if status != http.StatusNoContent && status != http.StatusBadRequest {
			t.Fatalf("answered %d", status)
		}
		for _, got := range hub.got {
			if got.origin != "other.example" || got.kind == "" || len(got.userIDs) != 1 || got.userIDs[0] != followers.users["ada"] {
				t.Fatalf("delivered %+v", got)
			}
		}
	})
}

// FuzzRelayPaths asks the device relay for arbitrary paths: it must never
// panic, and LiveKit signalling is relayed only for rtc paths that cannot
// climb out of /livekit, without a session; anything else needs one.
func FuzzRelayPaths(f *testing.F) {
	for _, seed := range []string{
		"/federated/other.example/livekit/rtc/v1?access_token=x", "/federated/other.example/livekit/rtc/../twirp",
		"/federated/other.example/api/v1/servers", "/federated//livekit/rtc", "/federated/other.example/livekit/rtc/%2e%2e",
	} {
		f.Add(seed)
	}
	f.Fuzz(func(t *testing.T, target string) {
		if !strings.HasPrefix(target, "/") {
			target = "/" + target
		}
		parsed, err := url.ParseRequestURI(target)
		if err != nil {
			return
		}
		trip := &roundTrip{}
		proxy := newMediaProxy(mediaPeers{trip: trip})
		recorder := serveMediaURL(proxy, parsed)
		if trip.got == nil {
			return
		}
		relayed := trip.got.URL.Path
		if recorder.Code != http.StatusOK || !liveKitPath(relayed) || trip.got.Header.Get("Authorization") != "" {
			t.Fatalf("relayed %q for %q", relayed, target)
		}
		if strings.Contains(relayed, "..") || !strings.HasPrefix(relayed, liveKitPrefix) {
			t.Fatalf("relayed %q outside LiveKit signalling", relayed)
		}
	})
}
