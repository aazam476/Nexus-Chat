package delivery

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/aazam476/nexus-chat/apps/push-relay/internal/handles"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/instances"
)

var now = time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)

type manualClock struct {
	mutex sync.Mutex
	now   time.Time
}

func (manual *manualClock) Now() time.Time {
	manual.mutex.Lock()
	defer manual.mutex.Unlock()
	return manual.now
}

func (manual *manualClock) advance(duration time.Duration) {
	manual.mutex.Lock()
	defer manual.mutex.Unlock()
	manual.now = manual.now.Add(duration)
}

// fakeHandles maps handle → (instance, target).
type fakeHandles struct {
	mutex    sync.Mutex
	owners   map[string]uuid.UUID
	targets  map[string]handles.Target
	used     []string
	rejected []string
	count    int64
	failures map[string]error
	countErr error
}

func newFakeHandles() *fakeHandles {
	return &fakeHandles{owners: map[string]uuid.UUID{}, targets: map[string]handles.Target{}, failures: map[string]error{}}
}

func (fake *fakeHandles) add(handle string, owner uuid.UUID, platform string) {
	fake.owners[handle] = owner
	fake.targets[handle] = handles.Target{Key: "key-" + handle, Platform: platform, AppID: "chat.nexus.app", Token: "token-" + handle}
}

func (fake *fakeHandles) Resolve(_ context.Context, instanceID uuid.UUID, handle string) (handles.Target, error) {
	if err := fake.failures[handle]; err != nil {
		return handles.Target{}, err
	}
	owner, found := fake.owners[handle]
	switch {
	case !found:
		return handles.Target{}, handles.ErrHandleUnknown
	case owner != instanceID:
		return handles.Target{}, handles.ErrWrongInstance
	}
	return fake.targets[handle], nil
}

func (fake *fakeHandles) Used(_ context.Context, target handles.Target) error {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	fake.used = append(fake.used, target.Key)
	return nil
}

func (fake *fakeHandles) TokenRejected(_ context.Context, target handles.Target) error {
	fake.mutex.Lock()
	defer fake.mutex.Unlock()
	fake.rejected = append(fake.rejected, target.Token)
	return errors.New("logged, not returned")
}

func (fake *fakeHandles) CountForInstance(context.Context, uuid.UUID) (int64, error) {
	return fake.count, fake.countErr
}

// recordingSender records messages and answers with the error set for a
// token.
type recordingSender struct {
	mutex    sync.Mutex
	messages []Message
	answers  map[string]error
}

func (sender *recordingSender) Send(_ context.Context, message Message) error {
	sender.mutex.Lock()
	defer sender.mutex.Unlock()
	sender.messages = append(sender.messages, message)
	return sender.answers[message.Token]
}

type fixture struct {
	service *Service
	handles *fakeHandles
	sender  *recordingSender
	clock   *manualClock
	home    instances.Instance
	other   instances.Instance
}

func newFixture(t *testing.T) fixture {
	t.Helper()
	fake := newFakeHandles()
	sender := &recordingSender{answers: map[string]error{}}
	clock := &manualClock{now: now}
	service := NewService(Dependencies{
		Handles: fake, Senders: map[string]Sender{handles.PlatformFCM: sender}, Clock: clock,
		Logger: slog.New(slog.DiscardHandler),
	})
	return fixture{
		service: service, handles: fake, sender: sender, clock: clock,
		home: instances.Instance{ID: uuid.New(), Domain: "home.example"}, other: instances.Instance{ID: uuid.New(), Domain: "other.example"},
	}
}
