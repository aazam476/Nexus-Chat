package relayhttp

import (
	"context"
	"encoding/base64"
	"errors"

	"github.com/aazam476/nexus-chat/apps/push-relay/internal/api"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/handles"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/instances"
)

var (
	errKeyNotBase64 = errors.New("instance_public_key must be unpadded base64url")
	errNoCredential = errors.New("sign the request as the handle's instance, or send the handle secret as a bearer token")
)

// CreateHandle exchanges a device's push token for a handle (§2.2).
func (routes *handlers) CreateHandle(
	ctx context.Context, request api.CreateHandleRequestObject,
) (api.CreateHandleResponseObject, error) {
	if allowed, wait := routes.handleLimits.Take(factsOf(ctx).clientIP); !allowed {
		return api.CreateHandle429JSONResponse{RateLimitedJSONResponse: rateLimited(wait)}, nil
	}
	body := request.Body
	instanceKey, err := base64.RawURLEncoding.DecodeString(body.InstancePublicKey)
	if err != nil {
		return api.CreateHandle400JSONResponse{ProblemJSONResponse: api.ProblemJSONResponse(problem("invalid_request", errKeyNotBase64))}, nil
	}
	created, err := routes.handles.Create(ctx, handles.Registration{
		Platform: string(body.Platform), Token: body.PushToken, InstanceKey: instanceKey, AppID: body.AppId,
	})
	if err != nil {
		return handleRefused(err)
	}
	return api.CreateHandle201JSONResponse{Handle: created.Handle, Secret: created.Secret}, nil
}

func handleRefused(err error) (api.CreateHandleResponseObject, error) {
	var blocked instances.BlockedError
	if errors.As(err, &blocked) {
		return api.CreateHandle403JSONResponse(blockedProblem(blocked)), nil
	}
	code := codeFor(err)
	switch code {
	case "":
		return nil, err
	case "instance_unknown":
		return api.CreateHandle404JSONResponse(problem(code, err)), nil
	default:
		return api.CreateHandle400JSONResponse{ProblemJSONResponse: api.ProblemJSONResponse(problem(code, err))}, nil
	}
}

// RotateHandleToken replaces the token behind a handle (§2.2).
func (routes *handlers) RotateHandleToken(
	ctx context.Context, request api.RotateHandleTokenRequestObject,
) (api.RotateHandleTokenResponseObject, error) {
	err := routes.handles.Rotate(ctx, request.Handle, factsOf(ctx).bearer, request.Body.PushToken)
	switch {
	case err == nil:
		return api.RotateHandleToken204Response{}, nil
	case errors.Is(err, handles.ErrHandleUnknown):
		return api.RotateHandleToken404JSONResponse(problem("handle_unknown", err)), nil
	case errors.Is(err, handles.ErrTokenInvalid):
		return api.RotateHandleToken400JSONResponse{ProblemJSONResponse: api.ProblemJSONResponse(problem("token_invalid", err))}, nil
	}
	return nil, err
}

// DeleteHandle deletes a handle for its instance or its device (§2.6).
func (routes *handlers) DeleteHandle(
	ctx context.Context, request api.DeleteHandleRequestObject,
) (api.DeleteHandleResponseObject, error) {
	facts := factsOf(ctx)
	var err error
	switch {
	case facts.signer != nil:
		err = routes.handles.DeleteForInstance(ctx, request.Handle, facts.signer.ID)
	case facts.bearer != "":
		err = routes.handles.DeleteWithSecret(ctx, request.Handle, facts.bearer)
	default:
		return api.DeleteHandle401JSONResponse{ProblemJSONResponse: api.ProblemJSONResponse(problem("unsigned", errNoCredential))}, nil
	}
	if errors.Is(err, handles.ErrHandleUnknown) {
		return api.DeleteHandle404JSONResponse(problem("handle_unknown", err)), nil
	}
	if err != nil {
		return nil, err
	}
	return api.DeleteHandle204Response{}, nil
}
