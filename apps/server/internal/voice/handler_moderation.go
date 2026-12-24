package voice

import (
	"context"
	"errors"

	"github.com/aazam476/nexus-chat/apps/server/internal/accounts"
	"github.com/aazam476/nexus-chat/apps/server/internal/api"
	"github.com/aazam476/nexus-chat/apps/server/internal/instanceconfig"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/apiresponse"
)

// ModerateVoiceMember answers PATCH /api/v1/servers/{serverId}/voice/members/{userId}.
func (handler *Handler) ModerateVoiceMember(ctx context.Context, request api.ModerateVoiceMemberRequestObject) (api.ModerateVoiceMemberResponseObject, error) {
	moderatorID, err := me(ctx)
	if err != nil {
		return nil, err
	}
	room, found := handler.service.rooms.whereIs(request.UserId)
	snapshot := handler.service.rooms.snapshot(room)
	if !found || snapshot.ServerID == nil || *snapshot.ServerID != request.ServerId {
		return api.ModerateVoiceMember409JSONResponse(apiresponse.Error("not_in_call", ErrNotInRoom)), nil
	}
	body := request.Body
	snapshot, err = handler.service.Moderate(ctx, moderatorID, request.UserId, Moderation{ServerMute: body.ServerMute, ServerDeaf: body.ServerDeaf, MoveTo: body.MoveTo})
	switch {
	case err == nil:
		return api.ModerateVoiceMember200JSONResponse(apiRoom(snapshot)), nil
	case errors.Is(err, ErrForbidden):
		return api.ModerateVoiceMember403JSONResponse(apiresponse.Error("missing_permission", err)), nil
	case errors.Is(err, ErrNotFound):
		return api.ModerateVoiceMember404JSONResponse(apiresponse.Error("not_found", err)), nil
	case errors.Is(err, ErrNotInRoom):
		return api.ModerateVoiceMember409JSONResponse(apiresponse.Error("not_in_call", err)), nil
	}
	return nil, err
}

// forbidden returns the 403 body when the caller is not an instance admin.
func (handler *Handler) forbidden(ctx context.Context) (*api.ForbiddenJSONResponse, error) {
	_, err := accounts.RequireInstanceAdmin(ctx, handler.users)
	if errors.Is(err, accounts.ErrForbidden) {
		response := api.ForbiddenJSONResponse(apiresponse.Error("forbidden", err))
		return &response, nil
	}
	return nil, err
}

// GetVoiceSettings answers GET /api/v1/admin/voice.
func (handler *Handler) GetVoiceSettings(ctx context.Context, _ api.GetVoiceSettingsRequestObject) (api.GetVoiceSettingsResponseObject, error) {
	if forbidden, err := handler.forbidden(ctx); err != nil || forbidden != nil {
		if forbidden != nil {
			return api.GetVoiceSettings403JSONResponse{ForbiddenJSONResponse: *forbidden}, nil
		}
		return nil, err
	}
	policy, err := handler.settings.Voice(ctx)
	if err != nil {
		return nil, err
	}
	healthy := handler.service.dependencies.TURN.TURNHealthy(ctx)
	return api.GetVoiceSettings200JSONResponse{Mode: api.VoiceSettingsMode(policy.Mode), P2pCap: policy.P2PCap, TurnHealthy: healthy}, nil
}

// UpdateVoiceSettings answers PUT /api/v1/admin/voice.
func (handler *Handler) UpdateVoiceSettings(ctx context.Context, request api.UpdateVoiceSettingsRequestObject) (api.UpdateVoiceSettingsResponseObject, error) {
	if forbidden, err := handler.forbidden(ctx); err != nil || forbidden != nil {
		if forbidden != nil {
			return api.UpdateVoiceSettings403JSONResponse{ForbiddenJSONResponse: *forbidden}, nil
		}
		return nil, err
	}
	err := handler.settings.SetVoice(ctx, instanceconfig.VoicePolicy{Mode: string(request.Body.Mode), P2PCap: request.Body.P2pCap})
	if errors.Is(err, instanceconfig.ErrInvalidVoice) {
		return api.UpdateVoiceSettings400JSONResponse{BadRequestJSONResponse: api.BadRequestJSONResponse(apiresponse.Error("invalid", err))}, nil
	}
	if err != nil {
		return nil, err
	}
	if err := handler.service.Rebalance(ctx); err != nil {
		return nil, err
	}
	return api.UpdateVoiceSettings204Response{}, nil
}
