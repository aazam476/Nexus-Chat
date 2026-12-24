package federationapi

import (
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aazam476/nexus-chat/apps/server/internal/federation"
	eventsstore "github.com/aazam476/nexus-chat/apps/server/internal/federationevents/store"
)

type followers struct {
	users map[string]uuid.UUID
	asked []eventsstore.LocalRecipientsParams
	err   error
}

func (f *followers) LocalRecipients(_ context.Context, arg eventsstore.LocalRecipientsParams) ([]eventsstore.LocalRecipientsRow, error) {
	f.asked = append(f.asked, arg)
	var rows []eventsstore.LocalRecipientsRow
	for _, name := range arg.Usernames {
		if id, found := f.users[name]; found {
			rows = append(rows, eventsstore.LocalRecipientsRow{ID: id, Username: name})
		}
	}
	return rows, f.err
}

type delivered struct {
	userIDs []uuid.UUID
	origin  string
	kind    string
	data    string
}

type devicesHub struct{ got []delivered }

func (hub *devicesHub) DeliverFederated(userIDs []uuid.UUID, origin, eventType string, data json.RawMessage) {
	hub.got = append(hub.got, delivered{userIDs: userIDs, origin: origin, kind: eventType, data: string(data)})
}

func eventsHandler(caller federation.Caller) (*Handler, *followers, *devicesHub) {
	ada := uuid.New()
	f, hub := &followers{users: map[string]uuid.UUID{"ada": ada}}, &devicesHub{}
	return NewHandler(Dependencies{
		Verifier: actor{caller: caller}, Recipients: f, Events: hub, Logger: slog.New(slog.DiscardHandler),
	}, http.NotFoundHandler()), f, hub
}

func postEvents(handler *Handler, body string) int {
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(context.Background(), http.MethodPost, Prefix+"/events", strings.NewReader(body)))
	return recorder.Code
}

func TestEventsReachOnlyTheirFollowers(t *testing.T) {
	handler, f, hub := eventsHandler(federation.Caller{Domain: "other.example"})

	status := postEvents(handler, `{"events":[
		{"id":1,"users":["ada","grace"],"type":"server_update","data":{"serverId":"x"}},
		{"id":2,"users":["grace"],"type":"server_update","data":{}},
		{"id":3,"users":["ada"],"type":"","data":{}}]}`)

	assert.Equal(t, http.StatusNoContent, status)
	require.Len(t, hub.got, 1, "grace does not follow other.example, and an event needs a type")
	assert.Equal(t, "other.example", hub.got[0].origin)
	assert.Equal(t, "server_update", hub.got[0].kind)
	assert.JSONEq(t, `{"serverId":"x"}`, hub.got[0].data)
	assert.Equal(t, "other.example", f.asked[0].Domain)
}

func TestBadEventBatchesAreRefused(t *testing.T) {
	handler, _, _ := eventsHandler(federation.Caller{Domain: "other.example", Actor: "ada"})
	assert.Equal(t, http.StatusBadRequest, postEvents(handler, `{"events":[]}`), "only an instance sends events")
	handler, f, hub := eventsHandler(federation.Caller{Domain: "other.example"})
	assert.Equal(t, http.StatusBadRequest, postEvents(handler, `{`))
	assert.Equal(t, http.StatusBadRequest, postEvents(handler, `{"events":[`+strings.Repeat(`{},`, 500)+`{}]}`))
	f.err = errors.New("database down")
	assert.Equal(t, http.StatusInternalServerError, postEvents(handler, `{"events":[{"users":["ada"],"type":"x","data":{}}]}`))
	assert.Empty(t, hub.got)
}
