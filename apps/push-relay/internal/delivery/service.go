package delivery

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	"github.com/google/uuid"

	"github.com/aazam476/nexus-chat/apps/push-relay/internal/clock"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/handles"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/instances"
)

// parallelSends bounds how many pushes of one batch are in flight at once.
const parallelSends = 16

// Handles is the part of [handles.Service] delivery needs.
type Handles interface {
	Resolve(ctx context.Context, instanceID uuid.UUID, handle string) (handles.Target, error)
	Used(ctx context.Context, target handles.Target) error
	TokenRejected(ctx context.Context, target handles.Target) error
	CountForInstance(ctx context.Context, instanceID uuid.UUID) (int64, error)
}

// Service delivers pushes.
type Service struct {
	handles Handles
	senders map[string]Sender
	limits  *Limits
	clock   clock.Clock
	logger  *slog.Logger
}

// Dependencies are what [NewService] needs. Senders maps a platform
// (handles.PlatformAPNs, handles.PlatformFCM) to its sender.
type Dependencies struct {
	Handles Handles
	Senders map[string]Sender
	Clock   clock.Clock
	Logger  *slog.Logger
}

// NewService returns a Service.
func NewService(dependencies Dependencies) *Service {
	return &Service{
		handles: dependencies.Handles, senders: dependencies.Senders,
		limits: NewLimits(dependencies.Handles, dependencies.Clock), clock: dependencies.Clock,
		logger: dependencies.Logger,
	}
}

// Deliver sends each push in a batch from instance and returns one result
// per push, in the same order.
func (service *Service) Deliver(ctx context.Context, instance instances.Instance, pushes []Push) []Result {
	results := make([]Result, len(pushes))
	if instance.Block != nil {
		for index := range results {
			results[index] = Result{Error: ErrorInstanceBlocked, Reason: instance.Block.Reason}
		}
		return results
	}
	slots := make(chan struct{}, parallelSends)
	var group sync.WaitGroup
	for index, push := range pushes {
		slots <- struct{}{}
		// Each goroutine sends one push and ends; Deliver waits for all of
		// them below before returning.
		group.Go(func() {
			defer func() { <-slots }()
			results[index] = service.deliverOne(ctx, instance, push)
		})
	}
	group.Wait()
	return results
}

// deliverOne checks and sends a single push.
func (service *Service) deliverOne(ctx context.Context, instance instances.Instance, push Push) Result {
	if len(push.Payload) > MaximumPayload {
		return Result{Error: ErrorPayloadTooLarge}
	}
	target, err := service.handles.Resolve(ctx, instance.ID, push.Handle)
	if err != nil {
		return service.unresolved(ctx, err)
	}
	if allowed, wait := service.limits.Allow(ctx, instance.ID, target.Key); !allowed {
		return Result{Error: ErrorRateLimited, RetryAfter: wait}
	}
	return service.send(ctx, target, push)
}

// unresolved turns a Resolve error into a result.
func (service *Service) unresolved(ctx context.Context, err error) Result {
	switch {
	case errors.Is(err, handles.ErrHandleUnknown):
		return Result{Error: ErrorHandleUnknown}
	case errors.Is(err, handles.ErrWrongInstance):
		return Result{Error: ErrorHandleWrongInstance}
	}
	service.logger.ErrorContext(ctx, "resolving push handle", slog.String("error", err.Error()))
	return Result{Error: ErrorDeliveryFailed}
}

func (service *Service) send(ctx context.Context, target handles.Target, push Push) Result {
	sender, found := service.senders[target.Platform]
	if !found {
		return Result{Error: ErrorDeliveryFailed}
	}
	err := sender.Send(ctx, Message{
		Token: target.Token, AppID: target.AppID, High: push.High, CollapseID: push.CollapseID,
		Expiration: service.clock.Now().Add(push.TTL), Payload: push.Payload,
	})
	if errors.Is(err, ErrTokenRejected) {
		service.logIf(ctx, "deleting rejected token", service.handles.TokenRejected(ctx, target))
		return Result{Error: ErrorHandleUnknown}
	}
	if err != nil {
		// The platform's error text never contains the token or payload.
		service.logger.WarnContext(ctx, "push not delivered",
			slog.String("platform", target.Platform), slog.String("error", err.Error()))
		return Result{Error: ErrorDeliveryFailed}
	}
	service.logIf(ctx, "recording handle use", service.handles.Used(ctx, target))
	return Result{}
}

func (service *Service) logIf(ctx context.Context, action string, err error) {
	if err != nil {
		service.logger.ErrorContext(ctx, action, slog.String("error", err.Error()))
	}
}
