package handles

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/aazam476/nexus-chat/apps/push-relay/internal/handles/store"
)

// Target is where a push for a handle goes.
type Target struct {
	// Key identifies the handle in rate limits and [Service.Used] without
	// repeating the handle itself.
	Key       string
	Platform  string
	AppID     string
	Token     string
	tokenHash []byte
}

// ErrWrongInstance means the handle is bound to another instance: the
// sender is not the instance the device registered with (spec §4.10 step 4).
var ErrWrongInstance = errors.New("the push handle belongs to another instance")

// Resolve returns the target of a push that instanceID sends to handle. A
// handle bound to another instance gives ErrWrongInstance after the same
// work as a usable one (the token is decrypted either way), so timing does
// not tell the caller anything more (docs/push-notifications.md §2.3).
func (service *Service) Resolve(ctx context.Context, instanceID uuid.UUID, handle string) (Target, error) {
	row, err := service.lookup(ctx, handle)
	if err != nil {
		return Target{}, err
	}
	token, openErr := service.box.Open(sealContext(row.HandleHash), row.SealedToken)
	if row.InstanceID != instanceID {
		return Target{}, ErrWrongInstance
	}
	if openErr != nil {
		return Target{}, fmt.Errorf("opening push token: %w", openErr)
	}
	return Target{
		Key: string(row.HandleHash), Platform: row.Platform, AppID: row.AppID,
		Token: string(token), tokenHash: row.TokenHash,
	}, nil
}

// Used records that a push went to target, for the unused-handle cleanup.
func (service *Service) Used(ctx context.Context, target Target) error {
	err := service.queries.TouchHandle(ctx, touchParams(target, service.clock.Now()))
	return wrapError("recording handle use", err)
}

// TokenRejected deletes every handle with target's token, after Apple or
// Google reported it invalid (§2.6).
func (service *Service) TokenRejected(ctx context.Context, target Target) error {
	_, err := service.queries.DeleteHandlesWithToken(ctx, target.tokenHash)
	return wrapError("deleting handles of a rejected token", err)
}

// CountForInstance returns how many handles an instance has, which sets its
// rate limit.
func (service *Service) CountForInstance(ctx context.Context, instanceID uuid.UUID) (int64, error) {
	count, err := service.queries.CountInstanceHandles(ctx, instanceID)
	return count, wrapError("counting handles", err)
}

func touchParams(target Target, now time.Time) store.TouchHandleParams {
	return store.TouchHandleParams{HandleHash: []byte(target.Key), Now: now}
}

func wrapError(action string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", action, err)
}
