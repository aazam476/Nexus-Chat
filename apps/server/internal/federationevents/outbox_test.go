package federationevents

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	accountsstore "github.com/aazam476/nexus-chat/apps/server/internal/accounts/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/federation"
	"github.com/aazam476/nexus-chat/apps/server/internal/federationevents/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/database"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/databasetest"
)

type fixedClock struct{ now time.Time }

func (clock *fixedClock) Now() time.Time { return clock.now }

// homes records batches as the users' home instances would receive them.
type homes struct {
	batches map[string][]Batch
	ids     []string
	status  int
	err     error
	sent    atomic.Int32
}

func (h *homes) Do(_ context.Context, domain string, request federation.Request) (*http.Response, error) {
	if h.err != nil {
		return nil, h.err
	}
	var batch Batch
	if err := json.Unmarshal(request.Body, &batch); err != nil {
		return nil, err
	}
	h.batches[domain] = append(h.batches[domain], batch)
	h.ids = append(h.ids, request.ID)
	h.sent.Add(1)
	return &http.Response{StatusCode: h.status, Body: io.NopCloser(strings.NewReader(""))}, nil
}

type fixture struct {
	outbox  *Outbox
	homes   *homes
	clock   *fixedClock
	users   *accountsstore.Queries
	local   uuid.UUID
	ada     uuid.UUID
	bob     uuid.UUID
	grace   uuid.UUID
	queries *store.Queries
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	pool := databasetest.NewPool(t)
	require.NoError(t, database.Migrate(t.Context(), pool, slog.New(slog.DiscardHandler)))
	f := &fixture{
		homes: &homes{batches: map[string][]Batch{}, status: http.StatusNoContent},
		clock: &fixedClock{now: time.Now().UTC()}, users: accountsstore.New(pool), queries: store.New(pool),
	}
	f.outbox = NewOutbox(f.queries, f.homes, f.clock, slog.New(slog.DiscardHandler))
	f.local = uuid.New()
	require.NoError(t, f.users.InsertUser(t.Context(), accountsstore.InsertUserParams{
		ID: f.local, Username: "local", DisplayName: "Local", Email: "local@example.com", CreatedAt: f.clock.now,
	}))
	f.ada = f.remote(t, "ada", "home.example")
	f.bob = f.remote(t, "bob", "home.example")
	f.grace = f.remote(t, "grace", "third.example")
	return f
}

func (f *fixture) remote(t *testing.T, name, domain string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	_, err := f.users.UpsertRemoteUser(t.Context(), accountsstore.UpsertRemoteUserParams{
		ID: id, Email: id.String() + "@remote.invalid", Username: name, HomeDomain: domain, DisplayName: name, Now: f.clock.now,
	})
	require.NoError(t, err)
	return id
}

// drain stores everything Forward queued, as Run would.
func (f *fixture) drain(t *testing.T) {
	t.Helper()
	for {
		select {
		case event := <-f.outbox.queue:
			f.outbox.store1(t.Context(), event)
		default:
			return
		}
	}
}

func TestEventsReachRemoteUsersHomesOnly(t *testing.T) {
	f := newFixture(t)
	f.outbox.Forward([]uuid.UUID{f.local, f.ada, f.bob, f.grace}, "server_update", map[string]string{"serverId": "s1"})
	f.outbox.Forward([]uuid.UUID{f.local}, "server_update", map[string]string{"serverId": "s2"})
	f.drain(t)

	f.outbox.deliver(t.Context())

	require.Len(t, f.homes.batches["home.example"], 1)
	events := f.homes.batches["home.example"][0].Events
	require.Len(t, events, 1, "an event only this instance's users get stays here")
	assert.ElementsMatch(t, []string{"ada", "bob"}, events[0].Users)
	assert.Equal(t, "server_update", events[0].Type)
	assert.JSONEq(t, `{"serverId":"s1"}`, string(events[0].Data))
	require.Len(t, f.homes.batches["third.example"], 1)
	assert.Equal(t, []string{"grace"}, f.homes.batches["third.example"][0].Events[0].Users)
	pending, err := f.queries.PendingDomains(t.Context())
	require.NoError(t, err)
	assert.Empty(t, pending, "delivered events leave the outbox")
	assert.Contains(t, f.homes.ids[0], "events-", "retries are idempotent")
}

func TestAFailingInstanceIsRetriedWithBackoffUntilEventsExpire(t *testing.T) {
	f := newFixture(t)
	f.homes.status = http.StatusServiceUnavailable
	f.outbox.Forward([]uuid.UUID{f.ada}, "mls_messages", map[string]int{"lastId": 1})
	f.drain(t)

	f.outbox.deliver(t.Context())
	f.outbox.deliver(t.Context())
	assert.Len(t, f.homes.batches["home.example"], 1, "the second try waits a second")
	f.clock.now = f.clock.now.Add(1100 * time.Millisecond)
	f.outbox.deliver(t.Context())
	assert.Len(t, f.homes.batches["home.example"], 2)
	assert.Equal(t, 2*time.Second, f.outbox.backoff["home.example"].next.Sub(f.clock.now), "then two")

	for range 20 {
		f.outbox.failed(t.Context(), "home.example", federation.ErrUnreachable)
	}
	assert.Equal(t, time.Hour, f.outbox.backoff["home.example"].next.Sub(f.clock.now), "at most an hour")

	f.homes.status = http.StatusNoContent
	f.clock.now = f.clock.now.Add(73 * time.Hour)
	f.outbox.deliver(t.Context())
	assert.Len(t, f.homes.batches["home.example"], 2, "after 72 hours the events are dropped, not sent")
	pending, err := f.queries.PendingDomains(t.Context())
	require.NoError(t, err)
	assert.Empty(t, pending)
}

func TestUnreachableInstancesAndBadDataAreLogged(t *testing.T) {
	f := newFixture(t)
	f.outbox.Forward([]uuid.UUID{f.ada}, "x", func() {})
	f.drain(t)
	pending, err := f.queries.PendingDomains(t.Context())
	require.NoError(t, err)
	assert.Empty(t, pending, "what cannot be encoded is not queued")

	f.homes.err = federation.ErrUnreachable
	f.outbox.Forward([]uuid.UUID{f.ada}, "x", 1)
	f.drain(t)
	f.outbox.deliver(t.Context())
	assert.Equal(t, 1, f.outbox.backoff["home.example"].failures)
}

func TestAFullQueueDropsEventsWithoutBlocking(t *testing.T) {
	f := newFixture(t)
	for range queueSize + 10 {
		f.outbox.Forward([]uuid.UUID{f.ada}, "x", 1)
	}
	assert.Len(t, f.outbox.queue, queueSize)
}

func TestRunStoresAndDeliversUntilStopped(t *testing.T) {
	f := newFixture(t)
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() {
		f.outbox.Run(ctx)
		close(done)
	}()
	f.outbox.Forward([]uuid.UUID{f.ada}, "x", 1)
	require.Eventually(t, func() bool { return f.homes.sent.Load() == 1 }, 5*time.Second, 50*time.Millisecond)
	cancel()
	<-done
}
