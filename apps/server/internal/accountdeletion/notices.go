package accountdeletion

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"time"

	"github.com/aazam476/nexus-chat/apps/server/internal/accountdeletion/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/federation"
)

const (
	// noticeBatch is how many notices one pass sends.
	noticeBatch = 100
	// noticeLifetime is how long a notice is retried before it is dropped.
	noticeLifetime = 30 * 24 * time.Hour
	// maximumBackoff is the longest wait between two attempts.
	maximumBackoff = 24 * time.Hour
)

// SendNotices tells other instances about deleted users, retrying failures
// with growing waits, and drops notices older than 30 days.
func (service *Service) SendNotices(ctx context.Context) error {
	now := service.dependencies.Clock.Now()
	if _, err := service.store.DropExpiredNotices(ctx, now.Add(-noticeLifetime)); err != nil {
		return fmt.Errorf("dropping expired notices: %w", err)
	}
	due, err := service.store.DueNotices(ctx, store.DueNoticesParams{NextAttemptAt: now, Limit: noticeBatch})
	if err != nil {
		return fmt.Errorf("listing notices: %w", err)
	}
	for _, notice := range due {
		if err := service.sendNotice(ctx, notice); err != nil {
			service.dependencies.Logger.WarnContext(ctx, "deletion notice failed", slog.String("domain", notice.Domain), slog.Any("error", err))
			wait := min(time.Minute<<min(notice.Attempts, 20), maximumBackoff)
			if err := service.store.PostponeNotice(ctx, store.PostponeNoticeParams{Domain: notice.Domain, Username: notice.Username, NextAttemptAt: now.Add(wait)}); err != nil {
				return fmt.Errorf("postponing notice: %w", err)
			}
			continue
		}
		if err := service.store.DeleteNotice(ctx, store.DeleteNoticeParams{Domain: notice.Domain, Username: notice.Username}); err != nil {
			return fmt.Errorf("removing sent notice: %w", err)
		}
	}
	return nil
}

// sendNotice sends POST /users/{name}/deleted, signed by this instance. A
// peer that answers 2xx or 404 (no such user there) is done with it.
func (service *Service) sendNotice(ctx context.Context, notice store.FederationDeletionNotice) error {
	response, err := service.dependencies.Sender.Do(ctx, notice.Domain, federation.Request{
		Method: http.MethodPost, Path: "/users/" + url.PathEscape(notice.Username) + "/deleted", Body: []byte("{}"),
	})
	if err != nil {
		return err
	}
	_ = response.Body.Close() //nolint:errcheck // nothing to read
	if response.StatusCode/100 == 2 || response.StatusCode == http.StatusNotFound {
		return nil
	}
	return fmt.Errorf("%s answered %d", notice.Domain, response.StatusCode)
}

// RemoteDeleted drops the remote account of a user that domain says was
// deleted at home, with everything that belongs to it here. Unknown users
// are not an error, so a peer can resend.
func (service *Service) RemoteDeleted(ctx context.Context, domain, name string) error {
	if _, err := service.store.DeleteRemoteUser(ctx, store.DeleteRemoteUserParams{HomeDomain: &domain, Username: name + "@" + domain}); err != nil {
		return fmt.Errorf("deleting remote account: %w", err)
	}
	return nil
}
