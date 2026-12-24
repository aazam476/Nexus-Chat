package federationapi

import (
	"context"
	"errors"

	"github.com/google/uuid"

	"github.com/aazam476/nexus-chat/apps/server/internal/api"
	"github.com/aazam476/nexus-chat/apps/server/internal/auth/session"
)

// UserInstances lists the instances a user uses servers on.
type UserInstances interface {
	UserInstances(ctx context.Context, userID uuid.UUID) ([]string, error)
}

// InstancesHandler serves GET /api/v1/users/me/instances to devices.
type InstancesHandler struct {
	instances UserInstances
}

// NewInstancesHandler returns the handler.
func NewInstancesHandler(instances UserInstances) *InstancesHandler {
	return &InstancesHandler{instances: instances}
}

// ListMyInstances answers GET /api/v1/users/me/instances.
func (handler *InstancesHandler) ListMyInstances(ctx context.Context, _ api.ListMyInstancesRequestObject) (api.ListMyInstancesResponseObject, error) {
	me, ok := session.PrincipalFrom(ctx)
	if !ok {
		return nil, errors.New("listing instances needs a signed-in device")
	}
	domains, err := handler.instances.UserInstances(ctx, me.UserID)
	if err != nil {
		return nil, err
	}
	return api.ListMyInstances200JSONResponse{Domains: append([]string{}, domains...)}, nil
}
