package handles

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/aazam476/nexus-chat/apps/push-relay/internal/clock"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/handles/store"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/instances"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/relaydb"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/tokenbox"
)

// Platforms a handle can deliver to.
const (
	PlatformAPNs = "apns"
	PlatformFCM  = "fcm"
)

// maximumTokenLength is far above real tokens (APNs: 64 hex characters,
// FCM: about 160) but stops a client storing arbitrary data.
const maximumTokenLength = 4096

// Errors returned by the Service.
var (
	// ErrHandleUnknown covers a handle that never existed, was deleted, is
	// bound to another instance, or was given with the wrong secret. One
	// error for all of them means a caller learns nothing about handles it
	// does not own.
	ErrHandleUnknown = errors.New("unknown push handle")
	ErrAppUnknown    = errors.New("the relay does not serve this app on this platform")
	ErrTokenInvalid  = errors.New("the push token must be 1 to 4096 characters")
)

// InstanceLookup finds a registered instance by key; [instances.Registry]
// satisfies it.
type InstanceLookup interface {
	ByKey(ctx context.Context, publicKey []byte) (instances.Instance, error)
}

// Apps lists the app IDs (bundle IDs or package names) the relay serves on
// each platform. Only the official apps and their beta tracks belong here.
type Apps map[string][]string

func (apps Apps) serves(platform string, appID string) bool {
	for _, served := range apps[platform] {
		if served == appID {
			return true
		}
	}
	return false
}

// Service creates, rotates, resolves and deletes handles.
type Service struct {
	pool      *pgxpool.Pool
	queries   *store.Queries
	instances InstanceLookup
	box       *tokenbox.Box
	apps      Apps
	clock     clock.Clock
}

// Dependencies are what [NewService] needs.
type Dependencies struct {
	Pool      *pgxpool.Pool
	Instances InstanceLookup
	Box       *tokenbox.Box
	Apps      Apps
	Clock     clock.Clock
}

// NewService returns a Service.
func NewService(dependencies Dependencies) *Service {
	return &Service{
		pool: dependencies.Pool, queries: store.New(dependencies.Pool), instances: dependencies.Instances,
		box: dependencies.Box, apps: dependencies.Apps, clock: dependencies.Clock,
	}
}

// Registration is what a device sends to get a handle.
type Registration struct {
	Platform    string
	Token       string
	InstanceKey []byte
	AppID       string
}

// Created is a new handle and the secret that lets the device rotate its
// token or delete the handle.
type Created struct {
	Handle string
	Secret string
}

// Create issues a handle bound to the instance with registration's key.
// The instance must be registered and not blocked.
func (service *Service) Create(ctx context.Context, registration Registration) (Created, error) {
	if !service.apps.serves(registration.Platform, registration.AppID) {
		return Created{}, ErrAppUnknown
	}
	if err := checkToken(registration.Token); err != nil {
		return Created{}, err
	}
	instance, err := service.instances.ByKey(ctx, registration.InstanceKey)
	if err != nil {
		return Created{}, err
	}
	if instance.Block != nil {
		return Created{}, instances.BlockedError{Reason: instance.Block.Reason}
	}
	created := Created{Handle: newCode(handlePrefix), Secret: newCode(secretPrefix)}
	err = relaydb.InTransaction(ctx, service.pool, func(transaction pgx.Tx) error {
		return service.insert(ctx, store.New(transaction), newHandle{instance.ID, registration, created})
	})
	if err != nil {
		return Created{}, err
	}
	return created, nil
}

// newHandle is a handle about to be saved.
type newHandle struct {
	instanceID   uuid.UUID
	registration Registration
	created      Created
}

func (service *Service) insert(ctx context.Context, queries *store.Queries, handle newHandle) error {
	instanceID, registration, created := handle.instanceID, handle.registration, handle.created
	hash := tokenHash(registration.Platform, registration.Token)
	err := queries.DeleteDuplicateHandles(ctx, store.DeleteDuplicateHandlesParams{InstanceID: instanceID, TokenHash: hash})
	if err != nil {
		return fmt.Errorf("replacing older handles for the token: %w", err)
	}
	handleHash := hashCode(handlePrefix, created.Handle)
	err = queries.InsertHandle(ctx, store.InsertHandleParams{
		HandleHash:  handleHash,
		SecretHash:  hashCode(secretPrefix, created.Secret),
		InstanceID:  instanceID,
		Platform:    registration.Platform,
		AppID:       registration.AppID,
		TokenHash:   hash,
		SealedToken: service.box.Seal(sealContext(handleHash), []byte(registration.Token)),
		CreatedAt:   service.clock.Now(),
	})
	if err != nil {
		return fmt.Errorf("saving handle: %w", err)
	}
	return nil
}

func checkToken(token string) error {
	if token == "" || len(token) > maximumTokenLength {
		return ErrTokenInvalid
	}
	return nil
}

// lookup returns the row for handle, or ErrHandleUnknown.
func (service *Service) lookup(ctx context.Context, handle string) (store.Handle, error) {
	hash := hashCode(handlePrefix, handle)
	if hash == nil {
		return store.Handle{}, ErrHandleUnknown
	}
	row, err := service.queries.HandleByHash(ctx, hash)
	if errors.Is(err, pgx.ErrNoRows) {
		return store.Handle{}, ErrHandleUnknown
	}
	if err != nil {
		return store.Handle{}, fmt.Errorf("looking up handle: %w", err)
	}
	return row, nil
}
