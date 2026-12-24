package main

import (
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"net/http"
	"os"
	"time"

	accountsstore "github.com/aazam476/nexus-chat/apps/server/internal/accounts/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/config"
	"github.com/aazam476/nexus-chat/apps/server/internal/federation"
	"github.com/aazam476/nexus-chat/apps/server/internal/federationapi"
	"github.com/aazam476/nexus-chat/apps/server/internal/federationevents"
	eventsstore "github.com/aazam476/nexus-chat/apps/server/internal/federationevents/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/identities"
	"github.com/aazam476/nexus-chat/apps/server/internal/instanceconfig"
	instanceconfigstore "github.com/aazam476/nexus-chat/apps/server/internal/instanceconfig/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/keypackages"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/clock"
	"github.com/aazam476/nexus-chat/apps/server/internal/remoteusers"
)

// federationTimeout bounds every request to another instance.
const federationTimeout = 15 * time.Second

// federationParts is how this instance talks to others.
type federationParts struct {
	client   *federation.Client
	verifier *federation.Verifier
	remote   *remoteusers.Service
	// outbox carries events to other instances' users.
	outbox *federationevents.Outbox
	// keyPackages and identities serve this instance's users and other instances.
	keyPackages *keypackages.Service
	identities  *identities.Service
}

// newFederation builds the peer directory, the signing client, the
// verifier of incoming requests and the remote accounts.
func (app *application) newFederation(configuration config.Config) (*federationParts, error) {
	httpClient, err := federationHTTPClient(configuration.FederationCAFile)
	if err != nil {
		return nil, err
	}
	system := clock.System{}
	settings := instanceconfig.NewService(instanceconfigstore.New(app.pool), system, configuration.Domain)
	directory := federation.NewDirectory(httpClient, system)
	client := federation.NewClient(federation.ClientOptions{
		Identity:  federation.Identity{Domain: settings.Domain, Key: app.secrets.FederationKey},
		Directory: directory, HTTP: httpClient, Policies: settings,
	})
	return &federationParts{
		client:   client,
		verifier: federation.NewVerifier(directory, settings, system),
		remote:   remoteusers.NewService(accountsstore.New(app.pool), client, system),
		outbox:   federationevents.NewOutbox(eventsstore.New(app.pool), client, system, app.logger),
	}, nil
}

// federationHTTPClient trusts the system's CAs, plus caFile's when set.
func federationHTTPClient(caFile string) (*http.Client, error) {
	transport := http.DefaultTransport.(*http.Transport).Clone() //nolint:forcetypeassert // the default transport is always this type
	pool, err := federationRoots(caFile)
	if err != nil {
		return nil, err
	}
	if pool != nil {
		transport.TLSClientConfig = &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}
	}
	return &http.Client{Transport: transport, Timeout: federationTimeout}, nil
}

// federationRoots are the system's root certificates and those in
// FEDERATION_CA_FILE, or nil (the system's alone) when it is not set. A
// private federation's CA usually issued this instance's certificate too,
// so the certificate manager trusts them as well.
func federationRoots(caFile string) (*x509.CertPool, error) {
	if caFile == "" {
		return nil, nil //nolint:nilnil // nil means the system's roots
	}
	pem, err := os.ReadFile(caFile) //nolint:gosec // the admin names this file
	if err != nil {
		return nil, fmt.Errorf("reading FEDERATION_CA_FILE: %w", err)
	}
	pool, err := x509.SystemCertPool()
	if err != nil {
		pool = x509.NewCertPool()
	}
	if !pool.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("FEDERATION_CA_FILE %s holds no PEM certificate", caFile)
	}
	return pool, nil
}

// federationAPI serves /federation/v1 for other instances, their act
// requests through this instance's own API.
func (app *application) federationAPI(api http.Handler) http.Handler {
	return federationapi.NewHandler(federationapi.Dependencies{
		Verifier: app.verifier, Users: accountsstore.New(app.pool), Identities: app.identities,
		KeyPackages: app.keyPackages, Remote: app.remote, Recipients: eventsstore.New(app.pool), Events: app.hub,
		Relationships: app.social, DirectMessages: app.social, Followers: eventsstore.New(app.pool), Notices: app.hub,
		Deletions: app.deletions, Logger: app.logger,
	}, api)
}

// federatedProxy relays devices' requests to servers on other instances.
func (app *application) federatedProxy() http.Handler {
	return federationapi.NewProxy(federationapi.ProxyDependencies{
		Authenticator: app.sessions, Accounts: accountsstore.New(app.pool), Sender: app.client,
		Instances: eventsstore.New(app.pool), Clock: clock.System{}, Logger: app.logger, Media: app.client,
	})
}
