package federationapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aazam476/nexus-chat/apps/server/internal/auth/session"
	"github.com/aazam476/nexus-chat/apps/server/internal/federation"
	"github.com/aazam476/nexus-chat/apps/server/internal/remoteusers"
)

// actor verifies every request as caller's, and counts how: heads are
// requests whose body was left to be checked as it is read.
type actor struct {
	caller federation.Caller
	heads  *int
}

func (a actor) Verify(*http.Request) (federation.Caller, error) { return a.caller, nil }

func (a actor) VerifyHead(*http.Request) (federation.Caller, error) {
	if a.heads != nil {
		*a.heads++
	}
	return a.caller, nil
}

type accounts struct {
	id  uuid.UUID
	err error
	got []string
}

func (a *accounts) Resolve(_ context.Context, domain, name string) (uuid.UUID, error) {
	a.got = append(a.got, name+"@"+domain)
	return a.id, a.err
}

// innerAPI records the request act passes on, as this instance's API would get it.
type innerAPI struct {
	request *http.Request
	body    string
	remote  session.Principal
}

func (api *innerAPI) ServeHTTP(writer http.ResponseWriter, request *http.Request) {
	api.request = request
	body, _ := io.ReadAll(request.Body)
	api.body = string(body)
	api.remote, _ = session.FederatedFrom(request.Context())
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(http.StatusCreated)
	_, _ = writer.Write([]byte(`{"ok":true}`))
}

func actHandler(caller federation.Caller, remote *accounts) (*Handler, *innerAPI) {
	api := &innerAPI{}
	return NewHandler(Dependencies{Verifier: actor{caller: caller}, Remote: remote, Logger: slog.New(slog.DiscardHandler)}, api), api
}

func act(handler *Handler, query url.Values, body string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, Prefix+"/act?"+query.Encode(), strings.NewReader(body))
	handler.ServeHTTP(recorder, request)
	return recorder
}

func TestActRunsTheRequestAsTheRemoteAccount(t *testing.T) {
	remote := &accounts{id: uuid.New()}
	handler, api := actHandler(federation.Caller{Domain: "home.example", Actor: "ada"}, remote)
	device := uuid.New()

	recorder := act(handler, url.Values{
		actMethod: {"POST"}, actPath: {"/api/v1/servers/1/channels?x=1"}, actDevice: {device.String()},
		actContentType: {"application/json"},
	}, `{"name":"general"}`)

	assert.Equal(t, http.StatusCreated, recorder.Code)
	assert.JSONEq(t, `{"ok":true}`, recorder.Body.String())
	assert.Equal(t, []string{"ada@home.example"}, remote.got)
	require.NotNil(t, api.request)
	assert.Equal(t, http.MethodPost, api.request.Method)
	assert.Equal(t, "/api/v1/servers/1/channels", api.request.URL.Path)
	assert.Equal(t, "1", api.request.URL.Query().Get("x"))
	assert.Equal(t, "application/json", api.request.Header.Get("Content-Type"))
	assert.JSONEq(t, `{"name":"general"}`, api.body)
	assert.Equal(t, session.Principal{UserID: remote.id, SessionID: device}, api.remote)
}

func TestActRefusesWhatItCannotServe(t *testing.T) {
	device := uuid.NewString()
	bad := []url.Values{
		{actMethod: {"GET"}, actPath: {"/api/v1/servers"}},
		{actMethod: {"TRACE"}, actPath: {"/api/v1/servers"}, actDevice: {device}},
		{actMethod: {"GET"}, actPath: {"/federation/v1/users/ada"}, actDevice: {device}},
		{actMethod: {"GET"}, actPath: {"/api/v1/gateway"}, actDevice: {device}},
		{actMethod: {"GET"}, actPath: {"/api/v1/servers/../admin/users"}, actDevice: {device}},
		{actMethod: {"GET"}, actPath: {"/api/v1//admin"}, actDevice: {device}},
		{actMethod: {"GET"}, actPath: {"/api/v1/%2e%2e/admin"}, actDevice: {device}},
		{actMethod: {"GET"}, actPath: {"/api/v1/x\\y"}, actDevice: {device}},
	}
	for _, query := range bad {
		handler, api := actHandler(federation.Caller{Domain: "home.example", Actor: "ada"}, &accounts{})
		recorder := act(handler, query, "")
		assert.Equal(t, http.StatusBadRequest, recorder.Code, query.Encode())
		assert.Nil(t, api.request, query.Encode())
	}
	handler, api := actHandler(federation.Caller{Domain: "home.example"}, &accounts{})
	recorder := act(handler, url.Values{actMethod: {"GET"}, actPath: {"/api/v1/servers"}, actDevice: {device}}, "")
	assert.Equal(t, http.StatusBadRequest, recorder.Code, "an instance acting for itself cannot act")
	assert.Nil(t, api.request)
}

func TestActReportsUsersItCannotResolve(t *testing.T) {
	cases := map[error]int{
		remoteusers.ErrNotFound:     http.StatusNotFound,
		remoteusers.ErrHomeFailed:   http.StatusBadGateway,
		errors.New("database down"): http.StatusInternalServerError,
	}
	for err, status := range cases {
		handler, api := actHandler(federation.Caller{Domain: "home.example", Actor: "ada"}, &accounts{err: err})
		recorder := act(handler, url.Values{actMethod: {"GET"}, actPath: {"/api/v1/servers"}, actDevice: {uuid.NewString()}}, "")
		assert.Equal(t, status, recorder.Code, err.Error())
		assert.Nil(t, api.request)
	}
}

func TestOnlyFilesAreNotHeldInMemory(t *testing.T) {
	heads := 0
	handler := NewHandler(Dependencies{
		Verifier: actor{caller: federation.Caller{Domain: "home.example", Actor: "ada"}, heads: &heads},
		Remote:   &accounts{id: uuid.New()}, Logger: slog.New(slog.DiscardHandler),
	}, &innerAPI{})
	upload := "/api/v1/conversations/" + uuid.NewString() + "/attachments"
	send := func(method, path string) int {
		heads = 0
		recorder := act(handler, url.Values{actMethod: {method}, actPath: {path}, actDevice: {uuid.NewString()}}, "ciphertext")
		require.Equal(t, http.StatusCreated, recorder.Code)
		return heads
	}

	assert.Equal(t, 1, send(http.MethodPost, upload+"?size=10"))
	assert.Zero(t, send(http.MethodGet, upload+"/"+uuid.NewString()), "a download has no body")
	assert.Zero(t, send(http.MethodPost, "/api/v1/servers?x="+upload), "only the path counts")
}

func TestTheServedPathIsTheOneTheAPISees(t *testing.T) {
	for target, want := range map[string]string{
		"/api/v1/servers?x=1":                                   "/api/v1/servers",
		"/federated/other.example/api/v1/servers?x=1":           "/api/v1/servers",
		"/federated/other.example":                              "/",
		"/federation/v1/act?path=%2Fapi%2Fv1%2Fservers%3Fx%3D1": "/api/v1/servers",
		"/federation/v1/act":                                    "",
		"/federation/v1/events?path=%2Fapi%2Fv1%2Fservers":      "/federation/v1/events",
	} {
		assert.Equal(t, want, ServedPath(httptest.NewRequestWithContext(t.Context(), http.MethodPost, target, nil)), target)
	}
}
