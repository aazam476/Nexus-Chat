package relayhttp

import (
	"context"
	"log/slog"
	"net/http"
	"time"

	"github.com/google/uuid"

	"github.com/aazam476/nexus-chat/apps/push-relay/internal/api"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/clock"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/delivery"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/handles"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/instances"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/ratelimit"
	"github.com/aazam476/nexus-chat/libs/httpsignature"
)

// Registration limits per client IP address (docs/push-notifications.md
// §2.5).
const (
	handlesPerIPPerHour   = 10
	instancesPerIPPerDay  = 100
	registrationBurstSize = 10
)

// Registry is the part of [instances.Registry] the API uses.
type Registry interface {
	Register(ctx context.Context, registration instances.Registration) (instances.Instance, error)
	ByKey(ctx context.Context, publicKey []byte) (instances.Instance, error)
}

// Handles is the part of [handles.Service] the API uses.
type Handles interface {
	Create(ctx context.Context, registration handles.Registration) (handles.Created, error)
	Rotate(ctx context.Context, handle string, secret string, token string) error
	DeleteWithSecret(ctx context.Context, handle string, secret string) error
	DeleteForInstance(ctx context.Context, handle string, instanceID uuid.UUID) error
}

// Deliverer is the part of [delivery.Service] the API uses.
type Deliverer interface {
	Deliver(ctx context.Context, instance instances.Instance, pushes []delivery.Push) []delivery.Result
}

// Dependencies are what [New] needs.
type Dependencies struct {
	Registry  Registry
	Handles   Handles
	Deliverer Deliverer
	Clock     clock.Clock
	Logger    *slog.Logger
	// ClientIPHeader names the header the load balancer puts the client's
	// address in (for example Fly-Client-IP). Empty means the connection's
	// own address is the client's.
	ClientIPHeader string
}

// handlers implements api.StrictServerInterface.
type handlers struct {
	registry       Registry
	handles        Handles
	deliverer      Deliverer
	handleLimits   *ratelimit.Limiter
	instanceLimits *ratelimit.Limiter
	logger         *slog.Logger
	clientIPHeader string
}

// New returns the relay's HTTP handler.
func New(dependencies Dependencies) http.Handler {
	routes := &handlers{
		registry:       dependencies.Registry,
		handles:        dependencies.Handles,
		deliverer:      dependencies.Deliverer,
		handleLimits:   ratelimit.New(ratelimit.Per(time.Hour, handlesPerIPPerHour, registrationBurstSize), dependencies.Clock),
		instanceLimits: ratelimit.New(ratelimit.Per(24*time.Hour, instancesPerIPPerDay, registrationBurstSize), dependencies.Clock),
		logger:         dependencies.Logger,
		clientIPHeader: dependencies.ClientIPHeader,
	}
	problems := problemWriter{logger: dependencies.Logger}
	strict := api.NewStrictHandlerWithOptions(routes, nil, api.StrictHTTPServerOptions{
		RequestErrorHandlerFunc:  problems.badRequest,
		ResponseErrorHandlerFunc: problems.internalError,
	})
	mux := http.NewServeMux()
	handler := api.HandlerWithOptions(strict, api.StdHTTPServerOptions{
		BaseRouter: mux, ErrorHandlerFunc: problems.badRequest,
	})
	signed := verifySignatures(dependencies.Registry, problems, handler)
	return limitBody(withClientIP(dependencies.ClientIPHeader, signed))
}

// limitBody refuses bodies over the signature profile's limit before
// anything reads them.
func limitBody(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		request.Body = http.MaxBytesReader(writer, request.Body, httpsignature.MaximumBody)
		next.ServeHTTP(writer, request)
	})
}

// GetHealth reports that the relay is running.
func (*handlers) GetHealth(context.Context, api.GetHealthRequestObject) (api.GetHealthResponseObject, error) {
	return api.GetHealth200JSONResponse{Status: api.HealthStatusOk}, nil
}
