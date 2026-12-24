package federationapi

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/aazam476/nexus-chat/apps/server/internal/federation"
)

type deletions struct {
	got []string
	err error
}

func (fake *deletions) RemoteDeleted(_ context.Context, domain, name string) error {
	fake.got = append(fake.got, name+"@"+domain)
	return fake.err
}

func postDeleted(handler *Handler, name string) int {
	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(context.Background(), http.MethodPost,
		Prefix+"/users/"+name+"/deleted", strings.NewReader("{}")))
	return recorder.Code
}

func TestAHomeInstanceDeletesItsUsersRemoteAccounts(t *testing.T) {
	dropped := &deletions{}
	handler := NewHandler(Dependencies{
		Verifier: actor{caller: federation.Caller{Domain: "home.example"}}, Deletions: dropped, Logger: slog.New(slog.DiscardHandler),
	}, http.NotFoundHandler())

	assert.Equal(t, http.StatusNoContent, postDeleted(handler, "grace"))
	assert.Equal(t, http.StatusNotFound, postDeleted(handler, "Not%20A%20Name"))
	assert.Equal(t, []string{"grace@home.example"}, dropped.got, "only for the caller's own domain")

	dropped.err = errors.New("database down")
	assert.Equal(t, http.StatusInternalServerError, postDeleted(handler, "grace"))
}
