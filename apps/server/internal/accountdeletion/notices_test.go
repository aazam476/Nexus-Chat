package accountdeletion

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func (f *fixture) queue(t *testing.T, domain, username string) {
	t.Helper()
	f.exec(t, `INSERT INTO federation_deletion_notices (domain, username, created_at, next_attempt_at) VALUES ($1, $2, $3, $3)`, domain, username, f.clock.now)
}

func TestNoticesLeaveWhenAPeerAcceptsOrDoesNotKnowTheUser(t *testing.T) {
	f := newFixture(t)
	f.queue(t, "yes.example", "ada")
	f.queue(t, "unknown.example", "ada")
	f.peers.status["yes.example"] = 204
	f.peers.status["unknown.example"] = 404

	require.NoError(t, f.service.SendNotices(t.Context()))
	assert.Zero(t, f.count(t, `SELECT count(*) FROM federation_deletion_notices`))
	assert.ElementsMatch(t, []string{"yes.example POST /users/ada/deleted", "unknown.example POST /users/ada/deleted"}, f.peers.sent)
}

func TestFailedNoticesAreRetriedWithGrowingWaitsThenDropped(t *testing.T) {
	f := newFixture(t)
	f.queue(t, "down.example", "ada")
	f.queue(t, "broken.example", "ada")
	f.peers.status["broken.example"] = 500

	require.NoError(t, f.service.SendNotices(t.Context()))
	assert.Equal(t, 2, f.count(t, `SELECT count(*) FROM federation_deletion_notices WHERE attempts = 1 AND next_attempt_at = $1`, start.Add(time.Minute)))

	f.clock.now = start.Add(30 * time.Second)
	require.NoError(t, f.service.SendNotices(t.Context()))
	assert.Len(t, f.peers.sent, 2, "not due again yet")

	f.clock.now = start.Add(time.Minute)
	require.NoError(t, f.service.SendNotices(t.Context()))
	assert.Equal(t, 2, f.count(t, `SELECT count(*) FROM federation_deletion_notices WHERE attempts = 2 AND next_attempt_at = $1`, f.clock.now.Add(2*time.Minute)))

	f.exec(t, `UPDATE federation_deletion_notices SET attempts = 40`)
	f.clock.now = start.Add(time.Hour)
	require.NoError(t, f.service.SendNotices(t.Context()))
	assert.Equal(t, 2, f.count(t, `SELECT count(*) FROM federation_deletion_notices WHERE next_attempt_at = $1`, f.clock.now.Add(maximumBackoff)))

	f.clock.now = start.Add(noticeLifetime + time.Second)
	require.NoError(t, f.service.SendNotices(t.Context()))
	assert.Zero(t, f.count(t, `SELECT count(*) FROM federation_deletion_notices`))
}

func TestARemoteAccountGoesWhenItsHomeSaysTheUserWasDeleted(t *testing.T) {
	f := newFixture(t)
	cyd := f.remote(t, "cyd", "far.example")
	other := f.remote(t, "cyd", "near.example")

	require.NoError(t, f.service.RemoteDeleted(t.Context(), "near.example", "nobody"))
	require.NoError(t, f.service.RemoteDeleted(t.Context(), "elsewhere.example", "cyd"))
	assert.Equal(t, 2, f.count(t, `SELECT count(*) FROM users WHERE id = ANY(ARRAY[$1, $2]::uuid[])`, cyd, other))

	require.NoError(t, f.service.RemoteDeleted(t.Context(), "far.example", "cyd"))
	assert.Zero(t, f.count(t, `SELECT count(*) FROM users WHERE id = $1`, cyd))
	assert.Equal(t, 1, f.count(t, `SELECT count(*) FROM users WHERE id = $1`, other))
}
