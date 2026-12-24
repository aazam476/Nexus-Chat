package accountdeletion

import (
	"context"
	"errors"

	"github.com/aazam476/nexus-chat/apps/server/internal/api"
	"github.com/aazam476/nexus-chat/apps/server/internal/auth/session"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/apiresponse"
)

var errNoPrincipal = errors.New("accountdeletion: no authenticated user")

// Handler serves the /api/v1/users/me/deletion endpoints.
type Handler struct{ service *Service }

// NewHandler returns a Handler.
func NewHandler(service *Service) *Handler { return &Handler{service: service} }

func caller(ctx context.Context) (session.Principal, error) {
	principal, ok := session.PrincipalFrom(ctx)
	if !ok {
		return session.Principal{}, errNoPrincipal
	}
	return principal, nil
}

func deletionOf(deletion Deletion) api.AccountDeletion {
	return api.AccountDeletion{RequestedAt: deletion.RequestedAt, DeleteAfter: deletion.DeleteAfter}
}

// GetMyAccountDeletion answers GET /api/v1/users/me/deletion.
func (handler *Handler) GetMyAccountDeletion(ctx context.Context, _ api.GetMyAccountDeletionRequestObject) (api.GetMyAccountDeletionResponseObject, error) {
	principal, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	deletion, err := handler.service.Get(ctx, principal.UserID)
	if errors.Is(err, ErrNotScheduled) {
		return api.GetMyAccountDeletion404JSONResponse(apiresponse.Error("not_scheduled", err)), nil
	}
	if err != nil {
		return nil, err
	}
	return api.GetMyAccountDeletion200JSONResponse(deletionOf(deletion)), nil
}

// ScheduleMyAccountDeletion answers POST /api/v1/users/me/deletion.
func (handler *Handler) ScheduleMyAccountDeletion(ctx context.Context, _ api.ScheduleMyAccountDeletionRequestObject) (api.ScheduleMyAccountDeletionResponseObject, error) {
	principal, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	deletion, err := handler.service.Schedule(ctx, principal)
	var owns *OwnsServersError
	switch {
	case err == nil:
		return api.ScheduleMyAccountDeletion200JSONResponse(deletionOf(deletion)), nil
	case errors.Is(err, session.ErrReauthenticationRequired):
		return api.ScheduleMyAccountDeletion403JSONResponse{
			ReauthenticationRequiredJSONResponse: api.ReauthenticationRequiredJSONResponse(apiresponse.Error("reauthentication_required", err)),
		}, nil
	case errors.As(err, &owns):
		return api.ScheduleMyAccountDeletion409JSONResponse(refusal(api.AccountDeletionRefusalCodeOwnsServers, err, owns.Servers)), nil
	case errors.Is(err, ErrLastAdmin):
		return api.ScheduleMyAccountDeletion409JSONResponse(refusal(api.AccountDeletionRefusalCodeLastAdmin, err, nil)), nil
	}
	return nil, err
}

func refusal(code api.AccountDeletionRefusalCode, err error, owned []OwnedServer) api.AccountDeletionRefusal {
	servers := make([]api.OwnedServer, 0, len(owned))
	for _, server := range owned {
		servers = append(servers, api.OwnedServer{Id: server.ID, Name: server.Name})
	}
	return api.AccountDeletionRefusal{Code: code, Message: err.Error(), Servers: servers}
}

// CancelMyAccountDeletion answers DELETE /api/v1/users/me/deletion.
func (handler *Handler) CancelMyAccountDeletion(ctx context.Context, _ api.CancelMyAccountDeletionRequestObject) (api.CancelMyAccountDeletionResponseObject, error) {
	principal, err := caller(ctx)
	if err != nil {
		return nil, err
	}
	err = handler.service.Cancel(ctx, principal.UserID)
	if errors.Is(err, ErrNotScheduled) {
		return api.CancelMyAccountDeletion404JSONResponse(apiresponse.Error("not_scheduled", err)), nil
	}
	if err != nil {
		return nil, err
	}
	return api.CancelMyAccountDeletion204Response{}, nil
}
