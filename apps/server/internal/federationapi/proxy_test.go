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
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	accountsstore "github.com/aazam476/nexus-chat/apps/server/internal/accounts/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/api"
	"github.com/aazam476/nexus-chat/apps/server/internal/auth/session"
	sessionstore "github.com/aazam476/nexus-chat/apps/server/internal/auth/session/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/federation"
	eventsstore "github.com/aazam476/nexus-chat/apps/server/internal/federationevents/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/clock"
)

type devices struct {
	device sessionstore.Session
	err    error
}

func (d devices) Authenticate(_ context.Context, token string) (sessionstore.Session, error) {
	if token != "nxs_good" {
		return sessionstore.Session{}, session.ErrInvalidSession
	}
	return d.device, d.err
}

type localUsers map[uuid.UUID]accountsstore.User

func (u localUsers) GetUserByID(_ context.Context, id uuid.UUID) (accountsstore.User, error) {
	user, found := u[id]
	if !found {
		return accountsstore.User{}, pgx.ErrNoRows
	}
	return user, nil
}

type hosting struct {
	sent   []federation.Request
	domain string
	err    error
}

func (h *hosting) Do(_ context.Context, domain string, request federation.Request) (*http.Response, error) {
	h.sent, h.domain = append(h.sent, request), domain
	if h.err != nil {
		return nil, h.err
	}
	return &http.Response{
		StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}, "Set-Cookie": {"x=1"}},
		Body: io.NopCloser(strings.NewReader(`{"servers":[]}`)),
	}, nil
}

type instances struct {
	recorded []eventsstore.RecordUserInstanceParams
	err      error
}

func (i *instances) RecordUserInstance(_ context.Context, arg eventsstore.RecordUserInstanceParams) error {
	i.recorded = append(i.recorded, arg)
	return i.err
}

type proxyFixture struct {
	proxy     *Proxy
	hosting   *hosting
	devices   *devices
	instances *instances
	device    uuid.UUID
	user      uuid.UUID
}

func newProxyFixture() *proxyFixture {
	userID, device := uuid.New(), uuid.New()
	f := &proxyFixture{hosting: &hosting{}, device: device, devices: &devices{device: sessionstore.Session{ID: device, UserID: userID}}}
	f.instances = &instances{}
	f.proxy = NewProxy(ProxyDependencies{
		Authenticator: f.devices, Accounts: localUsers{userID: {ID: userID, Username: "ada"}}, Sender: f.hosting,
		Instances: f.instances, Clock: clock.Fixed{Time: time.Now()}, Logger: slog.New(slog.DiscardHandler),
	})
	f.user = userID
	return f
}

func (f *proxyFixture) serve(method, target, token, body string) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(context.Background(), method, target, strings.NewReader(body))
	if token != "" {
		request.Header.Set("Authorization", "Bearer "+token)
	}
	request.Header.Set("Content-Type", "application/json")
	f.proxy.ServeHTTP(recorder, request)
	return recorder
}

func TestTheProxyRelaysADevicesRequestAsAnActRequest(t *testing.T) {
	f := newProxyFixture()

	recorder := f.serve(http.MethodPost, "/federated/other.example/api/v1/servers/join?code=abc", "nxs_good", `{"x":1}`)

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.JSONEq(t, `{"servers":[]}`, recorder.Body.String())
	assert.Equal(t, "application/json", recorder.Header().Get("Content-Type"))
	assert.Empty(t, recorder.Header().Get("Set-Cookie"), "only harmless headers come back")
	require.Len(t, f.hosting.sent, 1)
	sent := f.hosting.sent[0]
	assert.Equal(t, "other.example", f.hosting.domain)
	assert.Equal(t, "ada", sent.Actor)
	assert.Equal(t, http.MethodPost, sent.Method)
	assert.JSONEq(t, `{"x":1}`, string(sent.Body))
	route, raw, _ := strings.Cut(sent.Path, "?")
	assert.Equal(t, "/act", route)
	require.Len(t, f.instances.recorded, 1, "the user now follows other.example")
	assert.Equal(t, f.user, f.instances.recorded[0].UserID)
	assert.Equal(t, "other.example", f.instances.recorded[0].Domain)
	f.instances.err = errors.New("database down")
	f.serve(http.MethodGet, "/federated/other.example/api/v1/servers", "nxs_good", "")
	assert.Len(t, f.instances.recorded, 1, "recorded at most hourly")
	f.serve(http.MethodGet, "/federated/third.example/api/v1/servers", "nxs_good", "")
	assert.Len(t, f.instances.recorded, 2)
	query, err := url.ParseQuery(raw)
	require.NoError(t, err)
	assert.Equal(t, url.Values{
		actMethod: {"POST"}, actPath: {"/api/v1/servers/join?code=abc"}, actDevice: {f.device.String()},
		actContentType: {"application/json"},
	}, query)
}

func TestTheProxyNeedsASessionAndAnAPIPath(t *testing.T) {
	f := newProxyFixture()
	assert.Equal(t, http.StatusUnauthorized, f.serve(http.MethodGet, "/federated/other.example/api/v1/servers", "", "").Code)
	assert.Equal(t, http.StatusUnauthorized, f.serve(http.MethodGet, "/federated/other.example/api/v1/servers", "nxs_bad", "").Code)
	for _, target := range []string{"/federated/other.example", "/federated//api/v1/servers", "/federated/other.example/admin", "/federated/other.example/api/v1/gateway"} {
		assert.Equal(t, http.StatusNotFound, f.serve(http.MethodGet, target, "nxs_good", "").Code, target)
	}
	f.devices.err = errors.New("database down")
	assert.Equal(t, http.StatusInternalServerError, f.serve(http.MethodGet, "/federated/other.example/api/v1/servers", "nxs_good", "").Code)
	assert.Empty(t, f.hosting.sent)
}

func TestTheProxyReportsInstancesItCannotReach(t *testing.T) {
	cases := map[error]struct {
		status int
		code   string
	}{
		federation.ErrDenied:      {http.StatusForbidden, "federation_denied"},
		federation.ErrNoDomain:    {http.StatusConflict, "federation_unavailable"},
		federation.ErrUnreachable: {http.StatusBadGateway, "instance_unreachable"},
	}
	for err, want := range cases {
		f := newProxyFixture()
		f.hosting.err = err
		recorder := f.serve(http.MethodGet, "/federated/other.example/api/v1/servers", "nxs_good", "")
		assert.Equal(t, want.status, recorder.Code, err.Error())
		assert.Contains(t, recorder.Body.String(), want.code)
	}
}

type followed struct {
	domains []string
	err     error
}

func (f followed) UserInstances(context.Context, uuid.UUID) ([]string, error) {
	return f.domains, f.err
}

func TestDevicesListTheInstancesTheirUserFollows(t *testing.T) {
	signedIn := session.WithPrincipal(t.Context(), session.Principal{UserID: uuid.New()})
	answer, err := NewInstancesHandler(followed{domains: []string{"other.example"}}).ListMyInstances(signedIn, api.ListMyInstancesRequestObject{})
	require.NoError(t, err)
	assert.Equal(t, api.ListMyInstances200JSONResponse{Domains: []string{"other.example"}}, answer)
	answer, err = NewInstancesHandler(followed{}).ListMyInstances(signedIn, api.ListMyInstancesRequestObject{})
	require.NoError(t, err)
	assert.Equal(t, api.ListMyInstances200JSONResponse{Domains: []string{}}, answer, "an empty list, never null")
	_, err = NewInstancesHandler(followed{err: errors.New("database down")}).ListMyInstances(signedIn, api.ListMyInstancesRequestObject{})
	require.Error(t, err)
	_, err = NewInstancesHandler(followed{}).ListMyInstances(t.Context(), api.ListMyInstancesRequestObject{})
	require.Error(t, err)
}
