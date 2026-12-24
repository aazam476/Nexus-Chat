package httpserver

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aazam476/nexus-chat/apps/server/internal/auth/session"
)

// TestFederatedOperationsExist keeps the allowlist in step with the
// contract, and keeps account, session and admin operations, and starting
// DMs, off it.
func TestFederatedOperationsExist(t *testing.T) {
	document, err := openapi3.NewLoader().LoadFromFile("../../api/openapi.yaml")
	require.NoError(t, err)
	operations := map[string]bool{}
	for path, item := range document.Paths.Map() {
		for _, operation := range item.Operations() {
			operations[goName(operation.OperationID)] = true
			if federatedOperations[goName(operation.OperationID)] {
				assert.NotRegexp(t, `^/api/v1/(admin|auth|users/me/|key-packages$|key-backup|friends|blocks|privacy|setup|push)`, path, operation.OperationID)
			}
		}
	}
	for operation := range federatedOperations {
		assert.True(t, operations[operation], operation)
	}
	// A DM is hosted by the instance of the user who starts it.
	for _, starting := range []string{"OpenDirectMessage", "CreateGroupConversation", "AddConversationMember"} {
		assert.True(t, operations[starting], starting)
		assert.False(t, federatedOperations[starting], starting)
	}
}

func runFederated(t *testing.T, operation string) (int, *session.Principal) {
	t.Helper()
	var seen *session.Principal
	next := func(ctx context.Context, _ http.ResponseWriter, _ *http.Request, _ any) (any, error) {
		if principal, ok := session.PrincipalFrom(ctx); ok {
			seen = &principal
		}
		return nil, nil
	}
	remote := session.Principal{UserID: uuid.New(), SessionID: uuid.New()}
	ctx := session.WithFederated(t.Context(), remote)
	recorder := httptest.NewRecorder()
	request := httptest.NewRequestWithContext(ctx, http.MethodGet, "/api/v1/servers", nil)
	request.Header.Set("Authorization", "Bearer nxs_good")
	_, err := requireSession(fakeAuthenticator{}, slog.New(slog.DiscardHandler))(next, operation)(ctx, recorder, request, nil)
	require.NoError(t, err)
	if seen != nil {
		assert.Equal(t, remote, *seen, "the request runs as the remote account, never a local session")
	}
	return recorder.Code, seen
}

func TestFederatedRequestsRunAsTheRemoteAccountOnTheAllowlistOnly(t *testing.T) {
	status, principal := runFederated(t, "GetServer")
	assert.Equal(t, http.StatusOK, status)
	assert.NotNil(t, principal)

	for _, operation := range []string{"ListSessions", "Login", "UpdateCurrentUser", "CreateServer", "ListAdminUsers", "UploadKeyPackages"} {
		status, principal = runFederated(t, operation)
		assert.Equal(t, http.StatusForbidden, status, operation)
		assert.Nil(t, principal, operation)
	}
}
