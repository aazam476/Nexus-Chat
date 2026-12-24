package accountdeletion

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDueAccountsArePurgedWithEverythingTheyOwn(t *testing.T) {
	f := newFixture(t)
	ada, bob := f.user(t, "ada"), f.user(t, "bob")
	avatar := uuid.New()
	f.exec(t, `UPDATE users SET avatar_id = $2, avatar_format = 'png' WHERE id = $1`, ada, avatar)
	f.exec(t, `INSERT INTO friendships (user_id, friend_id, created_at) VALUES ($1, $2, now()), ($2, $1, now())`, ada, bob)
	f.remote(t, "cyd", "far.example")
	f.exec(t, `INSERT INTO federation_user_instances (user_id, domain, last_used_at) VALUES ($1, 'servers.example', now())`, bob)
	_, err := f.service.Schedule(t.Context(), f.recent(ada))
	require.NoError(t, err)

	removed, err := f.service.Purge(t.Context())
	require.NoError(t, err)
	assert.Zero(t, removed, "not due yet")

	f.clock.now = start.Add(GracePeriod)
	removed, err = f.service.Purge(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 1, removed)
	assert.Zero(t, f.count(t, `SELECT count(*) FROM users WHERE id = $1`, ada))
	assert.Zero(t, f.count(t, `SELECT count(*) FROM friendships`))
	assert.Equal(t, 1, f.count(t, `SELECT count(*) FROM users WHERE id = $1`, bob))
	assert.Equal(t, []string{"avatars/" + avatar.String()}, f.files.deleted)
	assert.Equal(t, 2, f.count(t, `SELECT count(*) FROM federation_deletion_notices WHERE username = 'ada' AND domain IN ('far.example', 'servers.example')`))
}

func TestAnAccountThatOwnsAServerAgainWaits(t *testing.T) {
	f := newFixture(t)
	ada := f.user(t, "ada")
	_, err := f.service.Schedule(t.Context(), f.recent(ada))
	require.NoError(t, err)
	f.exec(t, `INSERT INTO servers (id, name, description, owner_id, created_at) VALUES ($1, 'Club', '', $2, now())`, uuid.New(), ada)

	f.clock.now = start.Add(GracePeriod)
	removed, err := f.service.Purge(t.Context())
	require.NoError(t, err)
	assert.Zero(t, removed)
	assert.Equal(t, 1, f.count(t, `SELECT count(*) FROM users WHERE id = $1`, ada))
}

func TestAFailedAvatarDeletionDoesNotStopThePurge(t *testing.T) {
	f := newFixture(t)
	ada := f.user(t, "ada")
	f.exec(t, `UPDATE users SET avatar_id = $2, avatar_format = 'png' WHERE id = $1`, ada, uuid.New())
	f.files.err = errors.New("disk gone")
	_, err := f.service.Schedule(t.Context(), f.recent(ada))
	require.NoError(t, err)
	f.clock.now = start.Add(GracePeriod)
	removed, err := f.service.Purge(t.Context())
	require.NoError(t, err)
	assert.Equal(t, 1, removed)
}

func TestRunPurgesAndSendsUntilStopped(t *testing.T) {
	f := newFixture(t)
	ada := f.user(t, "ada")
	f.remote(t, "cyd", "far.example")
	f.peers.status["far.example"] = 204
	_, err := f.service.Schedule(t.Context(), f.recent(ada))
	require.NoError(t, err)
	f.clock.now = start.Add(GracePeriod)

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { f.service.Run(ctx, time.Millisecond); close(done) }()
	require.Eventually(t, func() bool {
		return f.count(t, `SELECT count(*) FROM users WHERE id = $1`, ada) == 0 &&
			f.count(t, `SELECT count(*) FROM federation_deletion_notices`) == 0
	}, 5*time.Second, 10*time.Millisecond)
	cancel()
	<-done
	assert.Contains(t, f.peers.sent, "far.example POST /users/ada/deleted")
}

func TestAPassLogsFailuresAndCarriesOn(t *testing.T) {
	f := newFixture(t)
	f.pool.Close()
	f.service.pass(t.Context()) // must not panic; both halves log their failure
}
