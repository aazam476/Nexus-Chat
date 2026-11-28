package relayhttp

import (
	"context"
	"encoding/base64"
	"errors"

	"github.com/aazam476/nexus-chat/apps/push-relay/internal/api"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/instances"
)

var errNotBase64 = errors.New("public_key and proof must be unpadded base64url")

// RegisterInstance registers an instance's push key (§2.1).
func (routes *handlers) RegisterInstance(
	ctx context.Context, request api.RegisterInstanceRequestObject,
) (api.RegisterInstanceResponseObject, error) {
	if allowed, wait := routes.instanceLimits.Take(factsOf(ctx).clientIP); !allowed {
		return api.RegisterInstance429JSONResponse{RateLimitedJSONResponse: rateLimited(wait)}, nil
	}
	body := request.Body
	publicKey, keyErr := base64.RawURLEncoding.DecodeString(body.PublicKey)
	proof, proofErr := base64.RawURLEncoding.DecodeString(body.Proof)
	if keyErr != nil || proofErr != nil {
		return api.RegisterInstance400JSONResponse{ProblemJSONResponse: api.ProblemJSONResponse(problem("invalid_request", errNotBase64))}, nil
	}
	instance, err := routes.registry.Register(ctx, instances.Registration{
		Domain: body.Domain, PublicKey: publicKey, Timestamp: body.Timestamp, Proof: proof,
	})
	if err != nil {
		return registrationRefused(err)
	}
	return api.RegisterInstance200JSONResponse{InstanceId: instance.ID, Domain: instance.Domain}, nil
}

func registrationRefused(err error) (api.RegisterInstanceResponseObject, error) {
	var blocked instances.BlockedError
	if errors.As(err, &blocked) {
		return api.RegisterInstance403JSONResponse(blockedProblem(blocked)), nil
	}
	code := codeFor(err)
	switch code {
	case "":
		return nil, err
	case "key_in_use":
		return api.RegisterInstance409JSONResponse(problem(code, err)), nil
	default:
		return api.RegisterInstance400JSONResponse{ProblemJSONResponse: api.ProblemJSONResponse(problem(code, err))}, nil
	}
}
