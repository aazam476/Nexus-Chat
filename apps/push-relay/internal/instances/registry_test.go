package instances

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRegisterChecksTheDomainPublishesTheKey(t *testing.T) {
	ctx := context.Background()
	home := newSigner(t)
	registry := newRegistry(t, publishedKeys{"home.example": home.public, "liar.example": newSigner(t).public})

	instance, err := registry.Register(ctx, home.register("home.example"))
	require.NoError(t, err)
	assert.Equal(t, "home.example", instance.Domain)
	again, err := registry.Register(ctx, home.register("home.example"))
	require.NoError(t, err)
	assert.Equal(t, instance.ID, again.ID, "registering again changes nothing")

	_, err = registry.Register(ctx, newSigner(t).register("liar.example"))
	require.ErrorIs(t, err, ErrKeyNotPublished, "the domain lists another key")
	_, err = registry.Register(ctx, newSigner(t).register("silent.example"))
	require.ErrorIs(t, err, ErrKeyNotPublished, "the domain publishes nothing")
	_, err = registry.Register(ctx, home.register("liar.example"))
	assert.ErrorIs(t, err, ErrKeyNotPublished, "a key cannot be registered for a domain that does not list it")
}

func TestRegisterRefusesBadRequestsBeforeFetching(t *testing.T) {
	registry := newRegistry(t, nil)
	key := newSigner(t)
	forged := key.register("home.example")
	forged.Proof[0] ^= 1

	_, err := registry.Register(context.Background(), key.register("localhost"))
	require.ErrorIs(t, err, ErrDomainInvalid)
	_, err = registry.Register(context.Background(), forged)
	assert.ErrorIs(t, err, ErrProofInvalid)
}

func TestANewKeyReplacesTheOldOneAndItsHandles(t *testing.T) {
	ctx := context.Background()
	oldKey, newKey := newSigner(t), newSigner(t)
	keys := publishedKeys{"home.example": oldKey.public}
	registry := newRegistry(t, keys)
	first, err := registry.Register(ctx, oldKey.register("home.example"))
	require.NoError(t, err)
	_, err = registry.pool.Exec(ctx, `INSERT INTO handles VALUES
		(decode(repeat('aa', 32), 'hex'), decode(repeat('bb', 32), 'hex'), $1, 'fcm', 'app',
		 decode(repeat('cc', 32), 'hex'), 'sealed', now(), now())`, first.ID)
	require.NoError(t, err)

	keys["home.example"] = newKey.public
	second, err := registry.Register(ctx, newKey.register("home.example"))
	require.NoError(t, err)

	assert.Equal(t, first.ID, second.ID)
	assert.Equal(t, newKey.public, second.PublicKey)
	_, err = registry.ByKey(ctx, oldKey.public)
	require.ErrorIs(t, err, ErrInstanceUnknown)
	var handles int
	require.NoError(t, registry.pool.QueryRow(ctx, "SELECT count(*) FROM handles").Scan(&handles))
	assert.Zero(t, handles, "handles bound to the old key are dropped")
}

func TestAKeyBelongsToOneDomain(t *testing.T) {
	ctx := context.Background()
	shared := newSigner(t)
	registry := newRegistry(t, publishedKeys{"home.example": shared.public, "copy.example": shared.public})
	_, err := registry.Register(ctx, shared.register("home.example"))
	require.NoError(t, err)

	_, err = registry.Register(ctx, shared.register("copy.example"))

	assert.ErrorIs(t, err, ErrKeyInUse)
}

func TestByKey(t *testing.T) {
	ctx := context.Background()
	home := newSigner(t)
	registry := newRegistry(t, publishedKeys{"home.example": home.public})
	registered, err := registry.Register(ctx, home.register("home.example"))
	require.NoError(t, err)

	found, err := registry.ByKey(ctx, home.public)
	require.NoError(t, err)
	assert.Equal(t, registered, found)
	assert.Nil(t, found.Block)

	_, err = registry.ByKey(ctx, newSigner(t).public)
	assert.ErrorIs(t, err, ErrInstanceUnknown)
}

func TestDatabaseFailuresAreReported(t *testing.T) {
	ctx := context.Background()
	home := newSigner(t)
	registry := newRegistry(t, publishedKeys{"home.example": home.public})
	registry.pool.Close()

	_, err := registry.Register(ctx, home.register("home.example"))
	require.ErrorContains(t, err, "checking the blocklist")
	_, err = registry.ByKey(ctx, home.public)
	require.ErrorContains(t, err, "looking up instance key")
	require.Error(t, registry.AddBlock(ctx, BlockKey, "k", "r"))
	_, err = registry.RemoveBlock(ctx, BlockKey, "k")
	require.Error(t, err)
	_, err = registry.Blocks(ctx)
	require.Error(t, err)
	assert.NotErrorIs(t, err, ErrInstanceUnknown)
}
