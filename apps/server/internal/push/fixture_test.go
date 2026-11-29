package push

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"errors"
	"log/slog"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/stretchr/testify/require"

	accountsstore "github.com/aazam476/nexus-chat/apps/server/internal/accounts/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/instanceconfig"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/clock"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/database"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/databasetest"
)

var now = time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)

// fakeSettings is the push mode and domain.
type fakeSettings struct {
	mutex  sync.Mutex
	mode   string
	domain string
	err    error
}

func (fake *fakeSettings) PushMode(context.Context) (string, error) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	return fake.mode, fake.err
}

func (fake *fakeSettings) SetPushMode(_ context.Context, mode string) error {
	if !slices.Contains([]string{instanceconfig.PushOfficial, instanceconfig.PushSelfHosted, instanceconfig.PushOff}, mode) {
		return instanceconfig.ErrInvalidPushMode
	}
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	fake.mode = mode
	return nil
}

func (fake *fakeSettings) Domain(context.Context) (string, error) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	return fake.domain, fake.err
}

type fakeMembers map[uuid.UUID][]uuid.UUID

func (fake fakeMembers) MemberIDs(_ context.Context, conversationID uuid.UUID) ([]uuid.UUID, error) {
	members, found := fake[conversationID]
	if !found {
		return nil, errors.New("no such conversation")
	}
	return members, nil
}

type fakePresence map[uuid.UUID]bool

func (fake fakePresence) Active(userID uuid.UUID) bool { return fake[userID] }

// fakeRelay records what reaches the relay and answers as told.
type fakeRelay struct {
	mutex       sync.Mutex
	registered  []string
	registerErr error
	batches     [][]relayPush
	answers     map[string]relayResult
	sendErr     error
	deleted     []string
	deleteErr   error
}

func (fake *fakeRelay) Register(_ context.Context, domain string, _ time.Time) error {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	fake.registered = append(fake.registered, domain)
	return fake.registerErr
}

func (fake *fakeRelay) Send(_ context.Context, pushes []relayPush) ([]relayResult, error) {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	if fake.sendErr != nil {
		return nil, fake.sendErr
	}
	fake.batches = append(fake.batches, pushes)
	results := make([]relayResult, len(pushes))
	for index, push := range pushes {
		result, found := fake.answers[push.Handle]
		if !found {
			result = relayResult{Accepted: true}
		}
		results[index] = result
	}
	return results, nil
}

func (fake *fakeRelay) DeleteHandle(_ context.Context, handle string) error {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	if fake.deleteErr != nil {
		return fake.deleteErr
	}
	fake.deleted = append(fake.deleted, handle)
	return nil
}

// fakeWebPush records Web Push messages; endpoints in gone answer 410.
type fakeWebPush struct {
	mutex    sync.Mutex
	messages []webPushMessage
	gone     map[string]bool
}

func (fake *fakeWebPush) Send(_ context.Context, message webPushMessage) error {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	fake.messages = append(fake.messages, message)
	if fake.gone[message.subscription.Endpoint] {
		return errSubscriptionGone
	}
	return nil
}

func (fake *fakeWebPush) PublicKey() string { return "BVapidKey" }

type fixture struct {
	service  *Service
	pool     *pgxpool.Pool
	settings *fakeSettings
	members  fakeMembers
	presence fakePresence
	relay    *fakeRelay
	webPush  *fakeWebPush
	pushKey  ed25519.PublicKey
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	pool := databasetest.NewPool(t)
	require.NoError(t, database.Migrate(context.Background(), pool, slog.New(slog.DiscardHandler)))
	pushKey, _, err := ed25519.GenerateKey(nil)
	require.NoError(t, err)
	f := &fixture{
		pool: pool, settings: &fakeSettings{mode: instanceconfig.PushOfficial, domain: "home.example"},
		members: fakeMembers{}, presence: fakePresence{}, relay: &fakeRelay{answers: map[string]relayResult{}},
		webPush: &fakeWebPush{gone: map[string]bool{}}, pushKey: pushKey,
	}
	f.service = NewService(Dependencies{
		Pool: pool, Settings: f.settings, Members: f.members, Presence: f.presence, Relay: f.relay,
		RelayURL: "https://relay.example", WebPush: f.webPush, PushKey: pushKey, AdminEmail: "admin@example.com",
		Clock: clock.Fixed{Time: now}, Logger: slog.New(slog.DiscardHandler),
	})
	return f
}

func (f *fixture) exec(t *testing.T, sql string, args ...any) {
	t.Helper()
	_, err := f.pool.Exec(context.Background(), sql, args...)
	require.NoError(t, err)
}

// device creates a user with one session.
func (f *fixture) device(t *testing.T, name string) Device {
	t.Helper()
	userID := uuid.New()
	require.NoError(t, accountsstore.New(f.pool).InsertUser(context.Background(), accountsstore.InsertUserParams{
		ID: userID, Username: name, DisplayName: name, Email: name + "@example.com", CreatedAt: now,
	}))
	return f.session(t, userID)
}

func (f *fixture) session(t *testing.T, userID uuid.UUID) Device {
	t.Helper()
	sessionID := uuid.New()
	hash := make([]byte, 32)
	_, _ = rand.Read(hash)
	f.exec(t, `INSERT INTO sessions (id, user_id, token_hash, device_name, created_at, last_seen_at, authenticated_at, expires_at)
		VALUES ($1, $2, $3, 'phone', $4, $4, $4, $5)`, sessionID, userID, hash, now, now.Add(time.Hour))
	return Device{UserID: userID, SessionID: sessionID}
}

func (f *fixture) relayDevice(t *testing.T, name string, handle string) Device {
	t.Helper()
	device := f.device(t, name)
	require.NoError(t, f.service.Register(context.Background(), device, Registration{Kind: kindRelay, Handle: handle}))
	return device
}

func (f *fixture) webPushDevice(t *testing.T, name string, endpoint string) Device {
	t.Helper()
	device := f.device(t, name)
	require.NoError(t, f.service.Register(context.Background(), device, webPushRegistration(endpoint)))
	return device
}

func webPushRegistration(endpoint string) Registration {
	p256dh := make([]byte, p256dhLength)
	p256dh[0] = 0x04
	return Registration{Kind: kindWebPush, Endpoint: endpoint, P256dh: p256dh, Auth: make([]byte, authLength)}
}

func (f *fixture) queuedDeletions(t *testing.T) []string {
	t.Helper()
	handles, err := f.service.queries.QueuedHandleDeletions(context.Background(), 100)
	require.NoError(t, err)
	return handles
}

func (f *fixture) registrations(t *testing.T) int {
	t.Helper()
	var count int
	require.NoError(t, f.pool.QueryRow(context.Background(), "SELECT count(*) FROM push_registrations").Scan(&count))
	return count
}

func handlesIn(batches [][]relayPush) []string {
	var handles []string
	for _, batch := range batches {
		for _, push := range batch {
			handles = append(handles, push.Handle)
		}
	}
	return handles
}
