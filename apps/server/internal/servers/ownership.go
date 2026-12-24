package servers

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/aazam476/nexus-chat/apps/server/internal/servers/store"
)

// ActionServerTransfer is a server given to another member.
const ActionServerTransfer = "server.transfer"

// ErrCannotOwn means the member cannot take the server over: it is the
// owner themself, an account on another instance, or one being deleted.
var ErrCannotOwn = errors.New("that member cannot own the server: choose a member with an account here that is not being deleted")

// TransferOwnership gives the server to another member; only its owner may.
func (service *Service) TransferOwnership(ctx context.Context, scope Scope, to uuid.UUID) error {
	a, err := service.load(ctx, scope)
	if err != nil {
		return err
	}
	if !a.owner() {
		return ErrForbidden
	}
	if to == scope.UserID {
		return ErrCannotOwn
	}
	eligible, err := service.store.TransferTarget(ctx, store.TransferTargetParams{ServerID: scope.ServerID, UserID: to})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNoMember
	}
	if err != nil {
		return err
	}
	if !eligible {
		return ErrCannotOwn
	}
	if err := service.store.SetServerOwner(ctx, store.SetServerOwnerParams{ID: scope.ServerID, OwnerID: to}); err != nil {
		return err
	}
	transferred := event(ActionServerTransfer, TargetKindMember, to, map[string]any{"from": scope.UserID.String()})
	return service.logged(ctx, scope, transferred, service.notify(ctx, scope.ServerID))
}

// Owned is a server someone owns, by ID and name.
type Owned struct {
	ID   uuid.UUID
	Name string
}

// OwnedBy lists the servers the user owns, by name.
func (service *Service) OwnedBy(ctx context.Context, userID uuid.UUID) ([]Owned, error) {
	rows, err := service.store.ServersOwnedBy(ctx, userID)
	if err != nil {
		return nil, err
	}
	owned := make([]Owned, 0, len(rows))
	for _, row := range rows {
		owned = append(owned, Owned{ID: row.ID, Name: row.Name})
	}
	return owned, nil
}
