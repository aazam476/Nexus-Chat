package main

import (
	"context"
	"path/filepath"
	"time"

	"github.com/google/uuid"

	"github.com/aazam476/nexus-chat/apps/server/internal/accountdeletion"
	"github.com/aazam476/nexus-chat/apps/server/internal/config"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/clock"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/filestore"
	"github.com/aazam476/nexus-chat/apps/server/internal/servers"
)

// deletionInterval is how often due accounts are purged and deletion
// notices for other instances are sent or retried.
const deletionInterval = 5 * time.Minute

// ownedServers lists a user's servers for accountdeletion.
type ownedServers struct{ service *servers.Service }

// OwnedBy implements accountdeletion.Servers.
func (owned ownedServers) OwnedBy(ctx context.Context, userID uuid.UUID) ([]accountdeletion.OwnedServer, error) {
	rows, err := owned.service.OwnedBy(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]accountdeletion.OwnedServer, 0, len(rows))
	for _, row := range rows {
		out = append(out, accountdeletion.OwnedServer{ID: row.ID, Name: row.Name})
	}
	return out, nil
}

// newDeletions makes the account deletion service; avatars live in the
// same file store as the profiles feature's.
func (app *application) newDeletions(configuration config.Config, serverService *servers.Service) *accountdeletion.Service {
	return accountdeletion.NewService(accountdeletion.Dependencies{
		Pool: app.pool, Servers: ownedServers{service: serverService},
		Files:  filestore.NewLocal(filepath.Join(configuration.DataDirectory, "files")),
		Sender: app.client, Clock: clock.System{}, Logger: app.logger,
	})
}
