package push

import (
	"context"
	"errors"

	"github.com/aazam476/nexus-chat/apps/server/internal/accounts"
	"github.com/aazam476/nexus-chat/apps/server/internal/api"
	"github.com/aazam476/nexus-chat/apps/server/internal/instanceconfig"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/apiresponse"
)

// forbidden returns the 403 body when the caller is not an instance admin.
func (handler *Handler) forbidden(ctx context.Context) (*api.ForbiddenJSONResponse, error) {
	_, err := accounts.RequireInstanceAdmin(ctx, handler.users)
	if errors.Is(err, accounts.ErrForbidden) {
		response := api.ForbiddenJSONResponse(apiresponse.Error("forbidden", err))
		return &response, nil
	}
	return nil, err
}

// GetPushSettings answers GET /api/v1/admin/push.
func (handler *Handler) GetPushSettings(ctx context.Context, _ api.GetPushSettingsRequestObject) (api.GetPushSettingsResponseObject, error) {
	if forbidden, err := handler.forbidden(ctx); err != nil || forbidden != nil {
		if forbidden != nil {
			return api.GetPushSettings403JSONResponse{ForbiddenJSONResponse: *forbidden}, nil
		}
		return nil, err
	}
	mode, err := handler.service.dependencies.Settings.PushMode(ctx)
	if err != nil {
		return nil, err
	}
	status, err := handler.service.Relay(ctx)
	if err != nil {
		return nil, err
	}
	relay := api.PushRelayStatus{State: api.PushRelayStatusState(status.State), CheckedAt: status.CheckedAt}
	if status.URL != "" {
		relay.Url = &status.URL
	}
	if status.Reason != "" {
		relay.Reason = &status.Reason
	}
	return api.GetPushSettings200JSONResponse{Mode: api.PushMode(mode), Relay: relay}, nil
}

// UpdatePushSettings answers PUT /api/v1/admin/push.
func (handler *Handler) UpdatePushSettings(ctx context.Context, request api.UpdatePushSettingsRequestObject) (api.UpdatePushSettingsResponseObject, error) {
	if forbidden, err := handler.forbidden(ctx); err != nil || forbidden != nil {
		if forbidden != nil {
			return api.UpdatePushSettings403JSONResponse{ForbiddenJSONResponse: *forbidden}, nil
		}
		return nil, err
	}
	err := handler.service.SetMode(ctx, string(request.Body.Mode))
	if errors.Is(err, instanceconfig.ErrInvalidPushMode) {
		return api.UpdatePushSettings400JSONResponse{BadRequestJSONResponse: api.BadRequestJSONResponse(apiresponse.Error("invalid", err))}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.UpdatePushSettings204Response{}, nil
}
