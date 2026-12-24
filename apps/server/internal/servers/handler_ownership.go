package servers

import (
	"context"
	"errors"

	"github.com/aazam476/nexus-chat/apps/server/internal/api"
	"github.com/aazam476/nexus-chat/apps/server/internal/auth/session"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/apiresponse"
)

// TransferServerOwnership answers PUT /api/v1/servers/{serverId}/owner.
func (handler *Handler) TransferServerOwnership(ctx context.Context, request api.TransferServerOwnershipRequestObject) (api.TransferServerOwnershipResponseObject, error) {
	principal, ok := session.PrincipalFrom(ctx)
	if !ok {
		return nil, errNoPrincipal
	}
	if err := principal.RequireRecent(handler.service.clock.Now()); err != nil {
		return api.TransferServerOwnership403JSONResponse(apiresponse.Error("reauthentication_required", err)), nil
	}
	err := handler.service.TransferOwnership(ctx, Scope{ServerID: request.ServerId, UserID: principal.UserID}, request.Body.UserId)
	switch {
	case err == nil:
		return api.TransferServerOwnership204Response{}, nil
	case errors.Is(err, ErrCannotOwn):
		return api.TransferServerOwnership422JSONResponse(apiresponse.Error("cannot_own", err)), nil
	}
	if out, refused := refusal[api.TransferServerOwnershipResponseObject, api.TransferServerOwnership403JSONResponse, api.TransferServerOwnership404JSONResponse, api.TransferServerOwnership422JSONResponse](err); refused {
		return out, nil
	}
	return nil, err
}
