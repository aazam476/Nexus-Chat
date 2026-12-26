package federationapi

import (
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	accountsstore "github.com/aazam476/nexus-chat/apps/server/internal/accounts/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/api"
	"github.com/aazam476/nexus-chat/apps/server/internal/attachments"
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
	files  []string
	domain string
	err    error
	// answer is the answer's body, and length what it says its length is.
	answer io.Reader
	length int64
}

func (h *hosting) Stream(_ context.Context, domain string, request federation.Request) (*http.Response, error) {
	h.sent, h.domain = append(h.sent, request), domain
	if request.File != nil {
		content, err := io.ReadAll(io.NewSectionReader(request.File.Content, 0, request.File.Size))
		if err != nil {
			return nil, err
		}
		h.files = append(h.files, string(content))
	}
	if h.err != nil {
		return nil, h.err
	}
	answer, length := h.answer, h.length
	if answer == nil {
		answer, length = strings.NewReader(`{"servers":[]}`), -1
	}
	return &http.Response{
		StatusCode: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}, "Set-Cookie": {"x=1"}},
		Body: io.NopCloser(answer), ContentLength: length,
	}, nil
}

// limits is an instance's attachment limit.
type limits struct {
	bytes int64
	err   error
}

func (l limits) AttachmentMaxBytes(context.Context) (int64, error) { return l.bytes, l.err }

type limiter struct{ keys []string }

func (l *limiter) Allow(key string) bool {
	l.keys = append(l.keys, key)
	return len(l.keys) <= 2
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

// serveBody posts a body of unknown length.
func (f *proxyFixture) serveBody(target string, body io.Reader) *httptest.ResponseRecorder {
	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(context.Background(), http.MethodPost, target, body)
	request.Header.Set("Authorization", "Bearer nxs_good")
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

// withFiles lets f's users send files of up to 1,000 bytes, two of them,
// and returns the folder they wait in.
func (f *proxyFixture) withFiles(t *testing.T) string {
	t.Helper()
	directory := filepath.Join(t.TempDir(), "relay")
	f.proxy.dependencies.Files = Files{Directory: directory, Limits: limits{bytes: 1000}, Limiter: &limiter{}}
	return directory
}

const relayedUpload = "/federated/other.example/api/v1/conversations/0195f0e0-0000-7000-8000-000000000001/attachments?size=5"

func TestTheProxySendsAFileFromDiskWithItsDigest(t *testing.T) {
	f := newProxyFixture()
	directory := f.withFiles(t)

	recorder := f.serve(http.MethodPost, relayedUpload, "nxs_good", "cipher")

	assert.Equal(t, http.StatusOK, recorder.Code)
	require.Len(t, f.hosting.sent, 1)
	sent := f.hosting.sent[0]
	assert.Nil(t, sent.Body)
	require.NotNil(t, sent.File)
	assert.Equal(t, []string{"cipher"}, f.hosting.files)
	assert.Equal(t, int64(6), sent.File.Size)
	assert.Equal(t, sha256.Sum256([]byte("cipher")), sent.File.SHA256)
	assert.Equal(t, "ada", sent.Actor)
	left, err := os.ReadDir(directory)
	require.NoError(t, err)
	assert.Empty(t, left, "nothing stays behind")
	_, err = sent.File.Content.ReadAt(make([]byte, 1), 0)
	assert.ErrorIs(t, err, os.ErrClosed)
}

func TestTheProxyRefusesFilesItsOwnInstanceWould(t *testing.T) {
	over := strings.Repeat("x", int(attachments.CiphertextAllowance(1000))+1)
	f := newProxyFixture()
	f.withFiles(t)
	assert.Equal(t, http.StatusOK, f.serve(http.MethodPost, relayedUpload, "nxs_good", over[1:]).Code, "exactly the limit")
	declared := f.serve(http.MethodPost, relayedUpload, "nxs_good", over)
	assert.Equal(t, http.StatusRequestEntityTooLarge, declared.Code)
	assert.Contains(t, declared.Body.String(), "attachment_too_large")
	undeclared := f.serveBody(relayedUpload, io.MultiReader(strings.NewReader(over)))
	assert.Equal(t, http.StatusRequestEntityTooLarge, undeclared.Code, "a body that does not say how long it is")
	assert.Equal(t, http.StatusTooManyRequests, f.serve(http.MethodPost, relayedUpload, "nxs_good", "x").Code)
	assert.Len(t, f.hosting.sent, 1)
	assert.Equal(t, http.StatusUnauthorized, f.serve(http.MethodPost, relayedUpload, "nxs_bad", "x").Code)
}

func TestAFileThatCannotBeTakenInIsNotSent(t *testing.T) {
	f := newProxyFixture()
	f.withFiles(t)
	broken := f.serveBody(relayedUpload, io.MultiReader(strings.NewReader("half"), iotest.ErrReader(errors.New("connection lost"))))
	assert.Equal(t, http.StatusBadRequest, broken.Code)
	assert.Contains(t, broken.Body.String(), "upload_failed")

	f.proxy.dependencies.Files.Limits = limits{err: errors.New("database down")}
	assert.Equal(t, http.StatusInternalServerError, f.serve(http.MethodPost, relayedUpload, "nxs_good", "x").Code)
	f = newProxyFixture()
	blocked := filepath.Join(f.withFiles(t), "x")
	f.proxy.dependencies.Files.Directory = blocked
	require.NoError(t, os.WriteFile(filepath.Dir(blocked), nil, 0o600))
	assert.Equal(t, http.StatusInternalServerError, f.serve(http.MethodPost, relayedUpload, "nxs_good", "x").Code)
	assert.Empty(t, f.hosting.sent)
}

func TestAnAnswerCutShortIsNotPassedOffAsWhole(t *testing.T) {
	f := newProxyFixture()
	f.hosting.answer, f.hosting.length = strings.NewReader("whole"), 5
	whole := f.serve(http.MethodGet, "/federated/other.example/api/v1/servers", "nxs_good", "")
	assert.Equal(t, "whole", whole.Body.String())
	assert.Equal(t, "5", whole.Header().Get("Content-Length"))

	for _, length := range []int64{5, -1} {
		cut := newProxyFixture()
		cut.hosting.answer = io.MultiReader(strings.NewReader("ha"), iotest.ErrReader(errors.New("peer went away")))
		cut.hosting.length = length
		require.Error(t, cut.transfer(t), "the device sees the transfer fail")
	}
}

// transfer reads an answer the way a device does, over a real connection,
// and returns what went wrong with it.
func (f *proxyFixture) transfer(t *testing.T) error {
	t.Helper()
	home := httptest.NewUnstartedServer(f.proxy)
	home.Config.ErrorLog = slog.NewLogLogger(slog.DiscardHandler, slog.LevelError)
	home.Start()
	defer home.Close()
	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, home.URL+"/federated/other.example/api/v1/servers", nil)
	require.NoError(t, err)
	request.Header.Set("Authorization", "Bearer nxs_good")
	response, err := http.DefaultClient.Do(request)
	if err != nil {
		return err
	}
	_, err = io.ReadAll(response.Body)
	return errors.Join(err, response.Body.Close())
}
