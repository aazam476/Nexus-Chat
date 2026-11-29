package push

import (
	"context"
	"errors"

	"github.com/aazam476/nexus-chat/apps/server/internal/api"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/apiresponse"
)

// GetNotificationPreferences answers GET /api/v1/notifications/preferences.
func (handler *Handler) GetNotificationPreferences(ctx context.Context, _ api.GetNotificationPreferencesRequestObject) (api.GetNotificationPreferencesResponseObject, error) {
	me, err := device(ctx)
	if err != nil {
		return nil, err
	}
	preferences, err := handler.service.Preferences(ctx, me.UserID)
	if err != nil {
		return nil, err
	}
	return api.GetNotificationPreferences200JSONResponse{Dnd: preferences.DND, ShowPreview: preferences.ShowPreview}, nil
}

// SetNotificationPreferences answers PUT /api/v1/notifications/preferences.
func (handler *Handler) SetNotificationPreferences(ctx context.Context, request api.SetNotificationPreferencesRequestObject) (api.SetNotificationPreferencesResponseObject, error) {
	me, err := device(ctx)
	if err != nil {
		return nil, err
	}
	preferences := Preferences{DND: request.Body.Dnd, ShowPreview: request.Body.ShowPreview}
	if err := handler.service.SetPreferences(ctx, me.UserID, preferences); err != nil {
		return nil, err
	}
	return api.SetNotificationPreferences204Response{}, nil
}

// ListNotificationScopes answers GET /api/v1/notifications/scopes.
func (handler *Handler) ListNotificationScopes(ctx context.Context, _ api.ListNotificationScopesRequestObject) (api.ListNotificationScopesResponseObject, error) {
	me, err := device(ctx)
	if err != nil {
		return nil, err
	}
	scopes, err := handler.service.Scopes(ctx, me.UserID)
	if err != nil {
		return nil, err
	}
	response := api.ListNotificationScopes200JSONResponse{Scopes: make([]api.NotificationScope, len(scopes))}
	for index, scope := range scopes {
		response.Scopes[index] = api.NotificationScope{
			Kind: api.NotificationScopeKind(scope.Kind), ScopeId: scope.ID,
			Level: api.NotificationLevel(scope.Level), MutedUntil: scope.MutedUntil,
		}
	}
	return response, nil
}

// SetNotificationScope answers PUT /api/v1/notifications/scopes/{kind}/{scopeId}.
func (handler *Handler) SetNotificationScope(ctx context.Context, request api.SetNotificationScopeRequestObject) (api.SetNotificationScopeResponseObject, error) {
	me, err := device(ctx)
	if err != nil {
		return nil, err
	}
	err = handler.service.SetScope(ctx, me.UserID, Scope{
		Kind: string(request.Kind), ID: request.ScopeId, Level: string(request.Body.Level), MutedUntil: request.Body.MutedUntil,
	})
	if errors.Is(err, ErrInvalidScope) {
		return api.SetNotificationScope400JSONResponse{BadRequestJSONResponse: api.BadRequestJSONResponse(apiresponse.Error("invalid", err))}, nil
	}
	if err != nil {
		return nil, err
	}
	return api.SetNotificationScope204Response{}, nil
}

// ResetNotificationScope answers DELETE /api/v1/notifications/scopes/{kind}/{scopeId}.
func (handler *Handler) ResetNotificationScope(ctx context.Context, request api.ResetNotificationScopeRequestObject) (api.ResetNotificationScopeResponseObject, error) {
	me, err := device(ctx)
	if err != nil {
		return nil, err
	}
	err = handler.service.ResetScope(ctx, me.UserID, string(request.Kind), request.ScopeId)
	if err != nil && !errors.Is(err, ErrInvalidScope) {
		return nil, err
	}
	return api.ResetNotificationScope204Response{}, nil
}
