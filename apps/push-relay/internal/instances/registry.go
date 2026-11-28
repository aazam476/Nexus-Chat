package instances

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/aazam476/nexus-chat/apps/push-relay/internal/clock"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/instances/store"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/relaydb"
)

// Instance is a registered instance.
type Instance struct {
	ID        uuid.UUID
	Domain    string
	PublicKey ed25519.PublicKey
	// Block is set when the operator blocked the instance's key or domain.
	Block *Block
}

// Registration is what an instance sends to register (§2.1).
type Registration struct {
	Domain    string
	PublicKey []byte
	// Timestamp is when the proof was made, in Unix seconds.
	Timestamp int64
	// Proof is the signature over [RegistrationMessage].
	Proof []byte
}

// KeyFetcher reads the push key a domain publishes in its
// /.well-known/nexus-chat. [WellKnown] is the real one.
type KeyFetcher interface {
	PushKey(ctx context.Context, domain string) ([]byte, error)
}

// Registry registers instances and looks them up by key.
type Registry struct {
	pool    *pgxpool.Pool
	queries *store.Queries
	fetcher KeyFetcher
	clock   clock.Clock
}

// NewRegistry returns a Registry backed by pool.
func NewRegistry(pool *pgxpool.Pool, fetcher KeyFetcher, clock clock.Clock) *Registry {
	return &Registry{pool: pool, queries: store.New(pool), fetcher: fetcher, clock: clock}
}

// Register checks a registration and records the instance. Registering the
// same domain and key again is harmless; a new key for a known domain
// replaces the old one and drops the handles bound to it.
func (registry *Registry) Register(ctx context.Context, registration Registration) (Instance, error) {
	if err := checkDomain(registration.Domain); err != nil {
		return Instance{}, err
	}
	if err := checkProof(registration, registry.clock.Now()); err != nil {
		return Instance{}, err
	}
	if block, err := registry.blockFor(ctx, registration.PublicKey, registration.Domain); err != nil || block != nil {
		return Instance{}, blockedOr(block, err)
	}
	published, err := registry.fetcher.PushKey(ctx, registration.Domain)
	if err != nil {
		return Instance{}, fmt.Errorf("%w: %w", ErrKeyNotPublished, err)
	}
	if !bytes.Equal(published, registration.PublicKey) {
		return Instance{}, ErrKeyNotPublished
	}
	var instance Instance
	err = relaydb.InTransaction(ctx, registry.pool, func(transaction pgx.Tx) error {
		var saveErr error
		instance, saveErr = registry.save(ctx, store.New(transaction), registration)
		return saveErr
	})
	return instance, err
}

// save inserts the instance, or replaces the key of a known domain.
func (registry *Registry) save(ctx context.Context, queries *store.Queries, registration Registration) (Instance, error) {
	now := registry.clock.Now()
	byKey, err := queries.InstanceByKey(ctx, registration.PublicKey)
	switch {
	case err == nil && byKey.Domain == registration.Domain:
		return fromRow(byKey), nil
	case err == nil:
		return Instance{}, ErrKeyInUse
	case !errors.Is(err, pgx.ErrNoRows):
		return Instance{}, fmt.Errorf("looking up instance key: %w", err)
	}
	byDomain, err := queries.InstanceByDomain(ctx, registration.Domain)
	if errors.Is(err, pgx.ErrNoRows) {
		row, insertErr := queries.InsertInstance(ctx, store.InsertInstanceParams{
			ID: uuid.New(), Domain: registration.Domain, PublicKey: registration.PublicKey, RegisteredAt: now,
		})
		return fromRow(row), wrap("registering instance", insertErr)
	}
	if err != nil {
		return Instance{}, fmt.Errorf("looking up instance domain: %w", err)
	}
	if err := queries.DeleteInstanceHandles(ctx, byDomain.ID); err != nil {
		return Instance{}, fmt.Errorf("dropping handles of the old key: %w", err)
	}
	row, err := queries.ReplaceInstanceKey(ctx, store.ReplaceInstanceKeyParams{
		ID: byDomain.ID, PublicKey: registration.PublicKey, UpdatedAt: now,
	})
	return fromRow(row), wrap("replacing instance key", err)
}

// ByKey returns the instance registered with publicKey, including any
// block that applies to it, or ErrInstanceUnknown.
func (registry *Registry) ByKey(ctx context.Context, publicKey []byte) (Instance, error) {
	row, err := registry.queries.InstanceByKey(ctx, publicKey)
	if errors.Is(err, pgx.ErrNoRows) {
		return Instance{}, ErrInstanceUnknown
	}
	if err != nil {
		return Instance{}, fmt.Errorf("looking up instance key: %w", err)
	}
	instance := fromRow(row)
	instance.Block, err = registry.blockFor(ctx, row.PublicKey, row.Domain)
	if err != nil {
		return Instance{}, err
	}
	return instance, nil
}

func fromRow(row store.Instance) Instance {
	return Instance{ID: row.ID, Domain: row.Domain, PublicKey: row.PublicKey}
}

// wrap adds context to err, keeping nil as nil.
func wrap(action string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", action, err)
}
