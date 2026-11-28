package instances

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestBlockedKeysAndDomainsCannotRegister(t *testing.T) {
	ctx := context.Background()
	blockedKey, blockedDomain := newSigner(t), newSigner(t)
	registry := newRegistry(t, publishedKeys{"a.example": blockedKey.public, "spam.example": blockedDomain.public})
	require.NoError(t, registry.AddBlock(ctx, BlockKey, KeyID(blockedKey.public), "leaked key"))
	require.NoError(t, registry.AddBlock(ctx, BlockDomain, "spam.example", "sent spam"))

	_, err := registry.Register(ctx, blockedKey.register("a.example"))
	assert.Equal(t, BlockedError{Reason: "leaked key"}, err)
	_, err = registry.Register(ctx, blockedDomain.register("spam.example"))
	assert.Equal(t, BlockedError{Reason: "sent spam"}, err)
	assert.Equal(t, "the relay operator blocked this instance: sent spam", err.Error())
}

func TestABlockAppliesToARegisteredInstanceUntilLifted(t *testing.T) {
	ctx := context.Background()
	home := newSigner(t)
	registry := newRegistry(t, publishedKeys{"home.example": home.public})
	_, err := registry.Register(ctx, home.register("home.example"))
	require.NoError(t, err)

	require.NoError(t, registry.AddBlock(ctx, BlockDomain, "home.example", "first"))
	require.NoError(t, registry.AddBlock(ctx, BlockDomain, "home.example", "updated reason"))
	require.NoError(t, registry.AddBlock(ctx, BlockKey, KeyID(home.public), "key reason"))
	instance, err := registry.ByKey(ctx, home.public)
	require.NoError(t, err)
	require.NotNil(t, instance.Block)
	assert.Equal(t, "key reason", instance.Block.Reason, "a key block wins over a domain block")

	blocks, err := registry.Blocks(ctx)
	require.NoError(t, err)
	require.Len(t, blocks, 2)
	assert.Equal(t, Block{Kind: BlockDomain, Value: "home.example", Reason: "updated reason", BlockedAt: now}, blocks[0])

	for _, block := range blocks {
		removed, err := registry.RemoveBlock(ctx, block.Kind, block.Value)
		require.NoError(t, err)
		assert.True(t, removed)
	}
	removed, err := registry.RemoveBlock(ctx, BlockKey, KeyID(home.public))
	require.NoError(t, err)
	assert.False(t, removed)
	instance, err = registry.ByKey(ctx, home.public)
	require.NoError(t, err)
	assert.Nil(t, instance.Block)
}

func TestBlockKindsAreChecked(t *testing.T) {
	registry := newRegistry(t, nil)

	assert.ErrorIs(t, registry.AddBlock(context.Background(), "planet", "x", "r"), ErrBlockKindInvalid)
}
