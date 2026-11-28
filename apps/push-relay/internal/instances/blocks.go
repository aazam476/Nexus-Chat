package instances

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/aazam476/nexus-chat/apps/push-relay/internal/instances/store"
)

// Kinds of block (spec §4.10 step 7).
const (
	// BlockKey blocks one instance key, written as its [KeyID].
	BlockKey = "key"
	// BlockDomain blocks a domain whatever key it registers.
	BlockDomain = "domain"
)

// Block is an operator's block on an instance key or domain.
type Block struct {
	Kind   string
	Value  string
	Reason string
	// BlockedAt is when the operator added the block.
	BlockedAt time.Time
}

// BlockedError is returned when a block stops a request. The reason is
// shown in the instance's Admin panel.
type BlockedError struct {
	Reason string
}

func (blocked BlockedError) Error() string {
	return "the relay operator blocked this instance: " + blocked.Reason
}

// blockedOr returns a BlockedError for block, or err when the lookup failed.
func blockedOr(block *Block, err error) error {
	if err != nil {
		return err
	}
	return BlockedError{Reason: block.Reason}
}

// blockFor returns the block that applies to a key or domain, or nil.
func (registry *Registry) blockFor(ctx context.Context, publicKey []byte, domain string) (*Block, error) {
	row, err := registry.queries.BlockFor(ctx, store.BlockForParams{Key: KeyID(publicKey), Domain: domain})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, fmt.Errorf("checking the blocklist: %w", err)
	}
	block := blockFromRow(row)
	return &block, nil
}

// AddBlock blocks a key or domain, or updates the reason of an existing
// block. Blocking takes effect on the next request; handles are kept so
// unblocking restores service.
func (registry *Registry) AddBlock(ctx context.Context, kind string, value string, reason string) error {
	if kind != BlockKey && kind != BlockDomain {
		return ErrBlockKindInvalid
	}
	err := registry.queries.InsertBlock(ctx, store.InsertBlockParams{
		Kind: kind, Value: value, Reason: reason, BlockedAt: registry.clock.Now(),
	})
	return wrap("adding block", err)
}

// RemoveBlock lifts a block and reports whether there was one.
func (registry *Registry) RemoveBlock(ctx context.Context, kind string, value string) (bool, error) {
	removed, err := registry.queries.DeleteBlock(ctx, store.DeleteBlockParams{Kind: kind, Value: value})
	if err != nil {
		return false, fmt.Errorf("removing block: %w", err)
	}
	return removed > 0, nil
}

// Blocks lists every block, oldest first.
func (registry *Registry) Blocks(ctx context.Context) ([]Block, error) {
	rows, err := registry.queries.Blocks(ctx)
	if err != nil {
		return nil, fmt.Errorf("listing blocks: %w", err)
	}
	blocks := make([]Block, 0, len(rows))
	for _, row := range rows {
		blocks = append(blocks, blockFromRow(row))
	}
	return blocks, nil
}

func blockFromRow(row store.Block) Block {
	return Block{Kind: row.Kind, Value: row.Value, Reason: row.Reason, BlockedAt: row.BlockedAt.UTC()}
}
