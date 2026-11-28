package handles

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRotateReplacesTheTokenForTheSecretHolder(t *testing.T) {
	fixture := newFixture(t)
	ctx := context.Background()
	created := fixture.create(t, fixture.home, "old-token")
	other := fixture.create(t, fixture.home, "other-token")

	require.ErrorIs(t, fixture.service.Rotate(ctx, created.Handle, other.Secret, "new-token"), ErrHandleUnknown)
	require.ErrorIs(t, fixture.service.Rotate(ctx, created.Handle, "", "new-token"), ErrHandleUnknown)
	require.ErrorIs(t, fixture.service.Rotate(ctx, created.Handle, created.Secret, ""), ErrTokenInvalid)
	require.NoError(t, fixture.service.Rotate(ctx, created.Handle, created.Secret, "new-token"))

	target, err := fixture.service.Resolve(ctx, fixture.home.ID, created.Handle)
	require.NoError(t, err)
	assert.Equal(t, "new-token", target.Token)
}

func TestDeleteNeedsTheSecretOrTheBoundInstance(t *testing.T) {
	fixture := newFixture(t)
	ctx := context.Background()
	byDevice := fixture.create(t, fixture.home, "device-token")
	byInstance := fixture.create(t, fixture.home, "instance-token")

	require.ErrorIs(t, fixture.service.DeleteWithSecret(ctx, byDevice.Handle, byInstance.Secret), ErrHandleUnknown)
	require.NoError(t, fixture.service.DeleteWithSecret(ctx, byDevice.Handle, byDevice.Secret))
	require.ErrorIs(t, fixture.service.DeleteWithSecret(ctx, byDevice.Handle, byDevice.Secret), ErrHandleUnknown)

	require.ErrorIs(t, fixture.service.DeleteForInstance(ctx, byInstance.Handle, fixture.other.ID), ErrHandleUnknown,
		"another instance cannot delete it")
	require.NoError(t, fixture.service.DeleteForInstance(ctx, byInstance.Handle, fixture.home.ID))
	require.ErrorIs(t, fixture.service.DeleteForInstance(ctx, byInstance.Handle, fixture.home.ID), ErrHandleUnknown)
	assert.ErrorIs(t, fixture.service.Rotate(ctx, byInstance.Handle, byInstance.Secret, "t"), ErrHandleUnknown)
}

func TestUnusedHandlesArePrunedAndUseIsRecorded(t *testing.T) {
	fixture := newFixture(t)
	ctx := context.Background()
	used := fixture.create(t, fixture.home, "used")
	idle := fixture.create(t, fixture.home, "idle")

	fixture.clock.now = start.Add(100 * 24 * time.Hour)
	target, err := fixture.service.Resolve(ctx, fixture.home.ID, used.Handle)
	require.NoError(t, err)
	require.NoError(t, fixture.service.Used(ctx, target))

	fixture.clock.now = start.Add(UnusedAfter + time.Hour)
	deleted, err := fixture.service.Prune(ctx)
	require.NoError(t, err)
	assert.Equal(t, int64(1), deleted)
	_, err = fixture.service.Resolve(ctx, fixture.home.ID, idle.Handle)
	require.ErrorIs(t, err, ErrHandleUnknown)
	_, err = fixture.service.Resolve(ctx, fixture.home.ID, used.Handle)
	assert.NoError(t, err)
}

func TestARejectedTokenDeletesEveryHandleUsingIt(t *testing.T) {
	fixture := newFixture(t)
	ctx := context.Background()
	home := fixture.create(t, fixture.home, "dead-token")
	other := fixture.create(t, fixture.other, "dead-token")
	kept := fixture.create(t, fixture.home, "live-token")

	target, err := fixture.service.Resolve(ctx, fixture.home.ID, home.Handle)
	require.NoError(t, err)
	require.NoError(t, fixture.service.TokenRejected(ctx, target))

	_, err = fixture.service.Resolve(ctx, fixture.home.ID, home.Handle)
	require.ErrorIs(t, err, ErrHandleUnknown)
	_, err = fixture.service.Resolve(ctx, fixture.other.ID, other.Handle)
	require.ErrorIs(t, err, ErrHandleUnknown)
	count, err := fixture.service.CountForInstance(ctx, fixture.home.ID)
	require.NoError(t, err)
	assert.Equal(t, int64(1), count)
	_, err = fixture.service.Resolve(ctx, fixture.home.ID, kept.Handle)
	assert.NoError(t, err)
}

func TestDatabaseFailuresAreReported(t *testing.T) {
	fixture := newFixture(t)
	ctx := context.Background()
	created := fixture.create(t, fixture.home, "token")
	target, err := fixture.service.Resolve(ctx, fixture.home.ID, created.Handle)
	require.NoError(t, err)
	fixture.pool.Close()

	_, err = fixture.service.Resolve(ctx, fixture.home.ID, created.Handle)
	require.ErrorContains(t, err, "looking up handle")
	require.Error(t, fixture.service.Used(ctx, target))
	require.Error(t, fixture.service.TokenRejected(ctx, target))
	_, err = fixture.service.CountForInstance(ctx, fixture.home.ID)
	require.Error(t, err)
	_, err = fixture.service.Prune(ctx)
	require.Error(t, err)
	require.Error(t, fixture.service.delete(ctx, []byte("x")))
	_, err = fixture.service.Create(ctx, Registration{Platform: PlatformFCM, Token: "t", InstanceKey: fixture.home.PublicKey, AppID: "chat.nexus.app"})
	assert.Error(t, err)
}
