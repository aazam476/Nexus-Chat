package relayhttp

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/aazam476/nexus-chat/apps/push-relay/internal/api"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/delivery"
)

// defaultTTL is how long the platform keeps trying when the instance does
// not say.
const defaultTTL = time.Hour

var errUnsigned = errors.New("pushes must be signed with the instance's registered key")

// SendPushes delivers a signed batch of pushes (§2.3).
func (routes *handlers) SendPushes(
	ctx context.Context, request api.SendPushesRequestObject,
) (api.SendPushesResponseObject, error) {
	signer := factsOf(ctx).signer
	if signer == nil {
		return api.SendPushes401JSONResponse(problem("unsigned", errUnsigned)), nil
	}
	pushes, err := readPushes(request.Body.Pushes)
	if err != nil {
		return api.SendPushes400JSONResponse{ProblemJSONResponse: api.ProblemJSONResponse(problem("invalid_request", err))}, nil
	}
	results := routes.deliverer.Deliver(ctx, *signer, pushes)
	response := api.SendPushes200JSONResponse{Results: make([]api.PushResult, len(results))}
	for index, result := range results {
		response.Results[index] = pushResult(result)
	}
	return response, nil
}

// readPushes checks a batch and converts it. A malformed push fails the
// whole request: it is a bug in the instance, not a property of a device.
func readPushes(batch []api.Push) ([]delivery.Push, error) {
	if len(batch) > delivery.MaximumBatch {
		return nil, fmt.Errorf("a batch holds at most %d pushes", delivery.MaximumBatch)
	}
	pushes := make([]delivery.Push, len(batch))
	for index, item := range batch {
		payload, err := base64.RawURLEncoding.DecodeString(item.Payload)
		if err != nil {
			return nil, fmt.Errorf("push %d: the payload must be unpadded base64url", index)
		}
		pushes[index] = delivery.Push{
			Handle:     item.Handle,
			High:       item.Priority == nil || *item.Priority == api.PushPriorityHigh,
			CollapseID: stringOr(item.CollapseId, ""),
			TTL:        time.Duration(intOr(item.TtlSeconds, int(defaultTTL/time.Second))) * time.Second,
			Payload:    payload,
		}
	}
	return pushes, nil
}

func stringOr(pointer *string, fallback string) string {
	if pointer == nil {
		return fallback
	}
	return *pointer
}

func intOr(pointer *int, fallback int) int {
	if pointer == nil {
		return fallback
	}
	return *pointer
}

func pushResult(result delivery.Result) api.PushResult {
	if result.Error == "" {
		return api.PushResult{Accepted: true}
	}
	code := api.PushResultError(result.Error)
	converted := api.PushResult{Accepted: false, Error: &code}
	if result.Error == delivery.ErrorRateLimited {
		seconds := retryAfterSeconds(result.RetryAfter)
		converted.RetryAfter = &seconds
	}
	if result.Reason != "" {
		reason := result.Reason
		converted.Reason = &reason
	}
	return converted
}
