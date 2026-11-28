package handles

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/aazam476/nexus-chat/apps/push-relay/internal/handles/store"
)

// UnusedAfter is how long a handle may go without a push before cleanup
// deletes it (docs/push-notifications.md §2.6).
const UnusedAfter = 180 * 24 * time.Hour

// Rotate replaces the token behind a handle when the OS issues a new one.
// The device proves it owns the handle with the secret from [Service.Create].
func (service *Service) Rotate(ctx context.Context, handle string, secret string, token string) error {
	if err := checkToken(token); err != nil {
		return err
	}
	row, err := service.owned(ctx, handle, secret)
	if err != nil {
		return err
	}
	updated, err := service.queries.ReplaceToken(ctx, store.ReplaceTokenParams{
		HandleHash:  row.HandleHash,
		TokenHash:   tokenHash(row.Platform, token),
		SealedToken: service.box.Seal(sealContext(row.HandleHash), []byte(token)),
		LastUsedAt:  service.clock.Now(),
	})
	if err != nil {
		return fmt.Errorf("replacing push token: %w", err)
	}
	if updated == 0 {
		return ErrHandleUnknown // deleted between the lookup and the update
	}
	return nil
}

// DeleteWithSecret deletes a handle on the device's request, for example
// when it leaves the instance.
func (service *Service) DeleteWithSecret(ctx context.Context, handle string, secret string) error {
	row, err := service.owned(ctx, handle, secret)
	if err != nil {
		return err
	}
	return service.delete(ctx, row.HandleHash)
}

// DeleteForInstance deletes a handle on its instance's request (logout,
// device removal, account deletion). Another instance gets ErrHandleUnknown.
func (service *Service) DeleteForInstance(ctx context.Context, handle string, instanceID uuid.UUID) error {
	row, err := service.lookup(ctx, handle)
	if err != nil {
		return err
	}
	if row.InstanceID != instanceID {
		return ErrHandleUnknown
	}
	return service.delete(ctx, row.HandleHash)
}

// owned returns the handle's row if secret is its secret.
func (service *Service) owned(ctx context.Context, handle string, secret string) (store.Handle, error) {
	row, err := service.lookup(ctx, handle)
	if err != nil {
		return store.Handle{}, err
	}
	if !sameHash(hashCode(secretPrefix, secret), row.SecretHash) {
		return store.Handle{}, ErrHandleUnknown
	}
	return row, nil
}

func (service *Service) delete(ctx context.Context, handleHash []byte) error {
	deleted, err := service.queries.DeleteHandle(ctx, handleHash)
	if err != nil {
		return fmt.Errorf("deleting handle: %w", err)
	}
	if deleted == 0 {
		return ErrHandleUnknown
	}
	return nil
}

// Prune deletes handles unused for [UnusedAfter] and returns how many.
func (service *Service) Prune(ctx context.Context) (int64, error) {
	deleted, err := service.queries.DeleteUnusedHandles(ctx, service.clock.Now().Add(-UnusedAfter))
	if err != nil {
		return 0, fmt.Errorf("deleting unused handles: %w", err)
	}
	return deleted, nil
}
