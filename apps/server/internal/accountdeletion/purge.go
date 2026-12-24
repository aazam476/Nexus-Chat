package accountdeletion

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/aazam476/nexus-chat/apps/server/internal/accountdeletion/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/database"
	"github.com/aazam476/nexus-chat/apps/server/internal/profiles"
)

// purgeBatch is how many due accounts one pass removes.
const purgeBatch = 100

// errStillOwns means a due account owns a server again; it waits.
var errStillOwns = errors.New("the account owns a server, so it is kept until the server is given away or deleted")

// Purge removes every account whose grace period has ended and returns how
// many it removed. An account that owns a server again is kept and logged;
// it is retried on the next pass.
func (service *Service) Purge(ctx context.Context) (int, error) {
	due, err := service.store.DueDeletions(ctx, store.DueDeletionsParams{PurgeAfter: service.dependencies.Clock.Now(), Limit: purgeBatch})
	if err != nil {
		return 0, fmt.Errorf("listing due deletions: %w", err)
	}
	removed := 0
	for _, userID := range due {
		err := service.purgeOne(ctx, userID)
		if err != nil {
			service.dependencies.Logger.WarnContext(ctx, "account deletion postponed", slog.String("user_id", userID.String()), slog.Any("error", err))
			continue
		}
		removed++
	}
	return removed, nil
}

// purgeOne deletes the user row, with everything that cascades from it, and
// queues a notice for every instance that may know the user, in one
// transaction; then it deletes their avatar picture.
func (service *Service) purgeOne(ctx context.Context, userID uuid.UUID) error {
	owns, err := service.store.OwnsServers(ctx, userID)
	if err != nil {
		return err
	}
	if owns {
		return errStillOwns
	}
	var avatar *uuid.UUID
	err = database.InTransaction(ctx, service.dependencies.Pool, func(transaction pgx.Tx) error {
		queries := service.store.WithTx(transaction)
		user, err := queries.LocalUserForPurge(ctx, userID)
		if err != nil {
			return err
		}
		avatar = user.AvatarID
		if err := service.queueNotices(ctx, queries, user.Username); err != nil {
			return err
		}
		_, err = queries.DeleteUser(ctx, userID)
		return err
	})
	if err != nil {
		return err
	}
	if avatar != nil {
		if err := service.dependencies.Files.Delete(ctx, profiles.AvatarKey(*avatar)); err != nil {
			service.dependencies.Logger.WarnContext(ctx, "deleting avatar", slog.Any("error", err))
		}
	}
	return nil
}

func (service *Service) queueNotices(ctx context.Context, queries *store.Queries, username string) error {
	peers, err := queries.KnownPeers(ctx)
	if err != nil {
		return err
	}
	now := service.dependencies.Clock.Now()
	for _, domain := range peers {
		if err := queries.QueueNotice(ctx, store.QueueNoticeParams{Domain: domain, Username: username, CreatedAt: now}); err != nil {
			return err
		}
	}
	return nil
}

// Run purges due accounts and sends deletion notices every interval until
// ctx is cancelled.
func (service *Service) Run(ctx context.Context, interval time.Duration) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		service.pass(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

func (service *Service) pass(ctx context.Context) {
	if removed, err := service.Purge(ctx); err != nil {
		service.dependencies.Logger.ErrorContext(ctx, "purging deleted accounts", slog.Any("error", err))
	} else if removed > 0 {
		service.dependencies.Logger.InfoContext(ctx, "deleted accounts", slog.Int("count", removed))
	}
	if err := service.SendNotices(ctx); err != nil {
		service.dependencies.Logger.ErrorContext(ctx, "sending deletion notices", slog.Any("error", err))
	}
}
