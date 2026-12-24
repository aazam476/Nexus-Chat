package main

import (
	"context"
	"crypto/x509"
	"path/filepath"

	"github.com/aazam476/nexus-chat/apps/server/internal/config"
	"github.com/aazam476/nexus-chat/apps/server/internal/instanceconfig"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/clock"
	setupstore "github.com/aazam476/nexus-chat/apps/server/internal/setup/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/tlsconfig"
)

// newCertificateManager watches DATA_DIR/tls for the HTTPS certificate,
// whose chain is checked against the system's roots and FEDERATION_CA_FILE.
func (app *application) newCertificateManager(configuration config.Config, roots *x509.CertPool) *tlsconfig.Manager {
	settings := setupstore.New(app.pool)
	return tlsconfig.NewManager(tlsconfig.ManagerOptions{
		Directory: filepath.Join(configuration.DataDirectory, "tls"),
		Domain: func(ctx context.Context) (string, error) {
			if configuration.Domain != "" {
				return configuration.Domain, nil
			}
			return settings.StoredString(ctx, instanceconfig.KeyInstanceDomain)
		},
		Clock:  clock.System{},
		Logger: app.logger,
		Roots:  roots,
	})
}
