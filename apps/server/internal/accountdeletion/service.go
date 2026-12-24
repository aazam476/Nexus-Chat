package accountdeletion

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/aazam476/nexus-chat/apps/server/internal/accountdeletion/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/auth/session"
	"github.com/aazam476/nexus-chat/apps/server/internal/federation"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/clock"
)

// GracePeriod is how long an account keeps working after its owner asks to
// delete it, so they can change their mind.
const GracePeriod = 30 * 24 * time.Hour

var (
	// ErrNotScheduled means the account is not scheduled for deletion.
	ErrNotScheduled = errors.New("the account is not scheduled for deletion")
	// ErrOwnsServers means the account owns servers, listed in [OwnsServersError].
	ErrOwnsServers = errors.New("give away or delete the servers you own first")
	// ErrLastAdmin means no other admin would be left to run the instance.
	ErrLastAdmin = errors.New("make someone else an instance admin first; you are the only one")
)

// OwnedServer is a server that blocks a deletion.
type OwnedServer struct {
	ID   uuid.UUID
	Name string
}

// OwnsServersError lists the servers that must be given away or deleted.
type OwnsServersError struct{ Servers []OwnedServer }

func (failure *OwnsServersError) Error() string { return ErrOwnsServers.Error() }

// Unwrap makes errors.Is(err, ErrOwnsServers) hold.
func (failure *OwnsServersError) Unwrap() error { return ErrOwnsServers }

// Servers lists the servers a user owns.
type Servers interface {
	OwnedBy(ctx context.Context, userID uuid.UUID) ([]OwnedServer, error)
}

// Files deletes a stored file, such as an avatar.
type Files interface {
	Delete(ctx context.Context, key string) error
}

// Sender signs and sends a request to another instance.
type Sender interface {
	Do(ctx context.Context, domain string, request federation.Request) (*http.Response, error)
}

// Dependencies are what the service needs.
type Dependencies struct {
	Pool    *pgxpool.Pool
	Servers Servers
	Files   Files
	Sender  Sender
	Clock   clock.Clock
	Logger  *slog.Logger
}

// Service schedules and carries out account deletions.
type Service struct {
	dependencies Dependencies
	store        *store.Queries
}

// NewService returns a Service.
func NewService(dependencies Dependencies) *Service {
	return &Service{dependencies: dependencies, store: store.New(dependencies.Pool)}
}

// Deletion is a scheduled deletion.
type Deletion struct {
	RequestedAt time.Time
	DeleteAfter time.Time
}

// Schedule asks for the caller's account to be deleted after the grace
// period. It needs a recent login and is refused while the account owns
// servers or is the last instance admin. Asking again returns the
// deletion already scheduled.
func (service *Service) Schedule(ctx context.Context, caller session.Principal) (Deletion, error) {
	now := service.dependencies.Clock.Now()
	if err := caller.RequireRecent(now); err != nil {
		return Deletion{}, err
	}
	if err := service.check(ctx, caller.UserID); err != nil {
		return Deletion{}, err
	}
	row, err := service.store.ScheduleDeletion(ctx, store.ScheduleDeletionParams{
		UserID: caller.UserID, RequestedAt: now, PurgeAfter: now.Add(GracePeriod),
	})
	if err != nil {
		return Deletion{}, fmt.Errorf("scheduling deletion: %w", err)
	}
	return Deletion{RequestedAt: row.RequestedAt.UTC(), DeleteAfter: row.PurgeAfter.UTC()}, nil
}

// check refuses a deletion that would leave servers or the instance without
// an owner.
func (service *Service) check(ctx context.Context, userID uuid.UUID) error {
	owned, err := service.dependencies.Servers.OwnedBy(ctx, userID)
	if err != nil {
		return err
	}
	if len(owned) > 0 {
		return &OwnsServersError{Servers: owned}
	}
	admin, err := service.isAdmin(ctx, userID)
	if err != nil || !admin {
		return err
	}
	others, err := service.store.OtherAdmins(ctx, userID)
	if err != nil {
		return fmt.Errorf("counting admins: %w", err)
	}
	if others == 0 {
		return ErrLastAdmin
	}
	return nil
}

func (service *Service) isAdmin(ctx context.Context, userID uuid.UUID) (bool, error) {
	admin, err := service.store.IsInstanceAdmin(ctx, userID)
	if err != nil {
		return false, fmt.Errorf("reading account: %w", err)
	}
	return admin, nil
}

// Get returns the caller's scheduled deletion.
func (service *Service) Get(ctx context.Context, userID uuid.UUID) (Deletion, error) {
	row, err := service.store.GetDeletion(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Deletion{}, ErrNotScheduled
	}
	if err != nil {
		return Deletion{}, fmt.Errorf("reading deletion: %w", err)
	}
	return Deletion{RequestedAt: row.RequestedAt.UTC(), DeleteAfter: row.PurgeAfter.UTC()}, nil
}

// Cancel keeps the caller's account.
func (service *Service) Cancel(ctx context.Context, userID uuid.UUID) error {
	cancelled, err := service.store.CancelDeletion(ctx, userID)
	if err != nil {
		return fmt.Errorf("cancelling deletion: %w", err)
	}
	if cancelled == 0 {
		return ErrNotScheduled
	}
	return nil
}
