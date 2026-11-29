package push

import (
	"context"
	"log/slog"
	"time"
)

// Background intervals.
const (
	// deletionInterval is how often queued handle deletions are sent.
	deletionInterval = time.Minute
	// registrationInterval is how often the instance registers with the
	// relay again (harmless when already registered), so a relay that
	// lost its records or a block that was lifted is noticed.
	registrationInterval = time.Hour
)

// Run sends queued pushes and does the relay housekeeping until ctx is
// cancelled. main starts it in its own goroutine and cancels ctx to stop
// it.
func (service *Service) Run(ctx context.Context) {
	deletions := time.NewTicker(deletionInterval)
	defer deletions.Stop()
	registrations := time.NewTicker(registrationInterval)
	defer registrations.Stop()
	service.EnsureRegistered(ctx)
	for {
		select {
		case <-ctx.Done():
			return
		case sent := <-service.queue:
			service.deliver(ctx, sent)
		case <-deletions.C:
			service.sendDeletions(ctx)
		case <-registrations.C:
			service.EnsureRegistered(ctx)
		}
	}
}

// logIf logs err, when there is one, as a failed action.
func (service *Service) logIf(ctx context.Context, action string, err error) {
	if err != nil && ctx.Err() == nil {
		service.dependencies.Logger.WarnContext(ctx, action, slog.String("error", err.Error()))
	}
}
