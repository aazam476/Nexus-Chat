package accountdeletion

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aazam476/nexus-chat/apps/server/internal/api"
	"github.com/aazam476/nexus-chat/apps/server/internal/auth/session"
)

func signedIn(ctx context.Context, principal session.Principal) context.Context {
	return session.WithPrincipal(ctx, principal)
}

func TestTheEndpointsScheduleReportAndCancel(t *testing.T) {
	f := newFixture(t)
	handler := NewHandler(f.service)
	ada := f.user(t, "ada")
	ctx := signedIn(t.Context(), f.recent(ada))

	got, err := handler.GetMyAccountDeletion(ctx, api.GetMyAccountDeletionRequestObject{})
	require.NoError(t, err)
	assert.IsType(t, api.GetMyAccountDeletion404JSONResponse{}, got)
	cancelled, err := handler.CancelMyAccountDeletion(ctx, api.CancelMyAccountDeletionRequestObject{})
	require.NoError(t, err)
	assert.IsType(t, api.CancelMyAccountDeletion404JSONResponse{}, cancelled)

	scheduled, err := handler.ScheduleMyAccountDeletion(ctx, api.ScheduleMyAccountDeletionRequestObject{})
	require.NoError(t, err)
	want := api.ScheduleMyAccountDeletion200JSONResponse{RequestedAt: start, DeleteAfter: start.Add(GracePeriod)}
	assert.Equal(t, want, scheduled)
	got, err = handler.GetMyAccountDeletion(ctx, api.GetMyAccountDeletionRequestObject{})
	require.NoError(t, err)
	assert.Equal(t, api.GetMyAccountDeletion200JSONResponse(want), got)

	cancelled, err = handler.CancelMyAccountDeletion(ctx, api.CancelMyAccountDeletionRequestObject{})
	require.NoError(t, err)
	assert.Equal(t, api.CancelMyAccountDeletion204Response{}, cancelled)
}

func TestTheScheduleEndpointExplainsRefusals(t *testing.T) {
	f := newFixture(t)
	handler := NewHandler(f.service)
	ada, bob := f.user(t, "ada"), f.user(t, "bob")
	club := uuid.New()
	f.owners.owned[ada] = []OwnedServer{{ID: club, Name: "Book club"}}
	f.exec(t, `UPDATE users SET is_instance_admin = true WHERE id = $1`, bob)

	stale := signedIn(t.Context(), session.Principal{UserID: ada, AuthenticatedAt: start.Add(-time.Hour)})
	out, err := handler.ScheduleMyAccountDeletion(stale, api.ScheduleMyAccountDeletionRequestObject{})
	require.NoError(t, err)
	assert.IsType(t, api.ScheduleMyAccountDeletion403JSONResponse{}, out)

	out, err = handler.ScheduleMyAccountDeletion(signedIn(t.Context(), f.recent(ada)), api.ScheduleMyAccountDeletionRequestObject{})
	require.NoError(t, err)
	assert.Equal(t, api.ScheduleMyAccountDeletion409JSONResponse{
		Code: api.AccountDeletionRefusalCodeOwnsServers, Message: ErrOwnsServers.Error(),
		Servers: []api.OwnedServer{{Id: club, Name: "Book club"}},
	}, out)

	out, err = handler.ScheduleMyAccountDeletion(signedIn(t.Context(), f.recent(bob)), api.ScheduleMyAccountDeletionRequestObject{})
	require.NoError(t, err)
	assert.Equal(t, api.ScheduleMyAccountDeletion409JSONResponse{
		Code: api.AccountDeletionRefusalCodeLastAdmin, Message: ErrLastAdmin.Error(), Servers: []api.OwnedServer{},
	}, out)
}

func TestTheEndpointsNeedASessionAndReportFailures(t *testing.T) {
	f := newFixture(t)
	handler := NewHandler(f.service)
	_, err := handler.GetMyAccountDeletion(t.Context(), api.GetMyAccountDeletionRequestObject{})
	require.ErrorIs(t, err, errNoPrincipal)
	_, err = handler.ScheduleMyAccountDeletion(t.Context(), api.ScheduleMyAccountDeletionRequestObject{})
	require.ErrorIs(t, err, errNoPrincipal)
	_, err = handler.CancelMyAccountDeletion(t.Context(), api.CancelMyAccountDeletionRequestObject{})
	require.ErrorIs(t, err, errNoPrincipal)

	ctx := signedIn(t.Context(), f.recent(uuid.New()))
	f.pool.Close()
	_, err = handler.GetMyAccountDeletion(ctx, api.GetMyAccountDeletionRequestObject{})
	require.Error(t, err)
	_, err = handler.ScheduleMyAccountDeletion(ctx, api.ScheduleMyAccountDeletionRequestObject{})
	require.Error(t, err)
	_, err = handler.CancelMyAccountDeletion(ctx, api.CancelMyAccountDeletionRequestObject{})
	require.Error(t, err)
	_, err = f.service.Purge(t.Context())
	require.Error(t, err)
	require.Error(t, f.service.SendNotices(t.Context()))
	require.Error(t, f.service.RemoteDeleted(t.Context(), "far.example", "cyd"))
}
