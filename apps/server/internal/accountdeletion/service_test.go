package accountdeletion

import (
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aazam476/nexus-chat/apps/server/internal/auth/session"
)

func TestADeletionIsScheduledAfterTheGracePeriodAndCanBeCancelled(t *testing.T) {
	f := newFixture(t)
	ada := f.user(t, "ada")

	_, err := f.service.Get(t.Context(), ada)
	require.ErrorIs(t, err, ErrNotScheduled)
	deletion, err := f.service.Schedule(t.Context(), f.recent(ada))
	require.NoError(t, err)
	assert.Equal(t, start, deletion.RequestedAt)
	assert.Equal(t, start.Add(GracePeriod), deletion.DeleteAfter)

	f.clock.now = start.Add(time.Hour)
	again, err := f.service.Schedule(t.Context(), f.recent(ada))
	require.NoError(t, err)
	assert.Equal(t, deletion, again, "asking again keeps the first date")
	got, err := f.service.Get(t.Context(), ada)
	require.NoError(t, err)
	assert.Equal(t, deletion, got)

	require.NoError(t, f.service.Cancel(t.Context(), ada))
	require.ErrorIs(t, f.service.Cancel(t.Context(), ada), ErrNotScheduled)
	_, err = f.service.Get(t.Context(), ada)
	require.ErrorIs(t, err, ErrNotScheduled)
}

func TestSchedulingNeedsARecentLogin(t *testing.T) {
	f := newFixture(t)
	ada := f.user(t, "ada")
	old := session.Principal{UserID: ada, AuthenticatedAt: start.Add(-time.Hour)}
	_, err := f.service.Schedule(t.Context(), old)
	require.ErrorIs(t, err, session.ErrReauthenticationRequired)
}

func TestAnOwnerMustGiveAwayTheirServersFirst(t *testing.T) {
	f := newFixture(t)
	ada := f.user(t, "ada")
	club := OwnedServer{ID: uuid.New(), Name: "Book club"}
	f.owners.owned[ada] = []OwnedServer{club}

	_, err := f.service.Schedule(t.Context(), f.recent(ada))
	require.ErrorIs(t, err, ErrOwnsServers)
	var owns *OwnsServersError
	require.ErrorAs(t, err, &owns)
	assert.Equal(t, []OwnedServer{club}, owns.Servers)

	failure := errors.New("database down")
	f.owners.err = failure
	_, err = f.service.Schedule(t.Context(), f.recent(ada))
	require.ErrorIs(t, err, failure)
}

func TestTheLastAdminCannotDeleteTheirAccount(t *testing.T) {
	f := newFixture(t)
	ada, bob := f.user(t, "ada"), f.user(t, "bob")
	f.exec(t, `UPDATE users SET is_instance_admin = true WHERE id = ANY($1)`, []uuid.UUID{ada, bob})

	_, err := f.service.Schedule(t.Context(), f.recent(ada))
	require.NoError(t, err, "bob is still an admin")
	_, err = f.service.Schedule(t.Context(), f.recent(bob))
	require.ErrorIs(t, err, ErrLastAdmin, "ada is leaving, so bob would be the last")

	require.NoError(t, f.service.Cancel(t.Context(), ada))
	_, err = f.service.Schedule(t.Context(), f.recent(bob))
	require.NoError(t, err)
}

func TestAnUnknownAccountCannotBeScheduled(t *testing.T) {
	f := newFixture(t)
	_, err := f.service.Schedule(t.Context(), f.recent(uuid.New()))
	require.Error(t, err)
}
