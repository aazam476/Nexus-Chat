package accountdeletion

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	accountsstore "github.com/aazam476/nexus-chat/apps/server/internal/accounts/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/auth/session"
	"github.com/aazam476/nexus-chat/apps/server/internal/federation"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/database"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/databasetest"
)

var start = time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)

type testClock struct{ now time.Time }

func (clock *testClock) Now() time.Time { return clock.now }

// owners answers OwnedBy from a map, or fails.
type owners struct {
	owned map[uuid.UUID][]OwnedServer
	err   error
}

func (fake *owners) OwnedBy(_ context.Context, userID uuid.UUID) ([]OwnedServer, error) {
	return fake.owned[userID], fake.err
}

// files records deletions.
type files struct {
	mutex   sync.Mutex
	deleted []string
	err     error
}

func (fake *files) Delete(_ context.Context, key string) error {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	fake.deleted = append(fake.deleted, key)
	return fake.err
}

// peers answers notices with a status per domain, or an error.
type peers struct {
	mutex  sync.Mutex
	status map[string]int
	sent   []string
}

var errUnreachable = errors.New("unreachable")

func (fake *peers) Do(_ context.Context, domain string, request federation.Request) (*http.Response, error) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	fake.sent = append(fake.sent, domain+" "+request.Method+" "+request.Path)
	status, ok := fake.status[domain]
	if !ok {
		return nil, errUnreachable
	}
	return &http.Response{StatusCode: status, Body: io.NopCloser(bytes.NewReader(nil))}, nil
}

type fixture struct {
	service  *Service
	pool     *pgxpool.Pool
	clock    *testClock
	owners   *owners
	files    *files
	peers    *peers
	accounts *accountsstore.Queries
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	pool := databasetest.NewPool(t)
	require.NoError(t, database.Migrate(context.Background(), pool, slog.New(slog.DiscardHandler)))
	f := &fixture{
		pool: pool, clock: &testClock{now: start}, owners: &owners{owned: map[uuid.UUID][]OwnedServer{}},
		files: &files{}, peers: &peers{status: map[string]int{}}, accounts: accountsstore.New(pool),
	}
	f.service = NewService(Dependencies{
		Pool: pool, Servers: f.owners, Files: f.files, Sender: f.peers, Clock: f.clock, Logger: slog.New(slog.DiscardHandler),
	})
	return f
}

func (f *fixture) user(t *testing.T, name string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	require.NoError(t, f.accounts.InsertUser(t.Context(), accountsstore.InsertUserParams{
		ID: id, Username: name, DisplayName: name, Email: name + "@example.com", CreatedAt: start,
	}))
	return id
}

func (f *fixture) exec(t *testing.T, sql string, arguments ...any) {
	t.Helper()
	_, err := f.pool.Exec(t.Context(), sql, arguments...)
	require.NoError(t, err)
}

func (f *fixture) count(t *testing.T, sql string, arguments ...any) int {
	t.Helper()
	var n int
	require.NoError(t, f.pool.QueryRow(t.Context(), sql, arguments...).Scan(&n))
	return n
}

// remote adds a remote account, as federation does for another instance's user.
func (f *fixture) remote(t *testing.T, name, domain string) uuid.UUID {
	t.Helper()
	id := uuid.New()
	f.exec(t, `INSERT INTO users (id, username, display_name, email, created_at, home_domain)
		VALUES ($1, $2, $3, $4, $5, $6)`, id, name+"@"+domain, name, id.String()+"@remote.invalid", start, domain)
	return id
}

// recent is a principal that logged in just now.
func (f *fixture) recent(userID uuid.UUID) session.Principal {
	return session.Principal{UserID: userID, SessionID: uuid.New(), AuthenticatedAt: f.clock.now}
}
