package identities

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aazam476/nexus-chat/apps/server/internal/identities/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/clock"
)

type fakeRemote struct {
	remote   map[uuid.UUID]Identity
	err      error
	consults int
}

func (fake *fakeRemote) RemoteIdentity(_ context.Context, userID uuid.UUID) (Identity, bool, error) {
	fake.consults++
	identity, found := fake.remote[userID]
	return identity, found, fake.err
}

func TestRemoteUsersIdentitiesComeFromTheirHome(t *testing.T) {
	remoteUser, localUser := uuid.New(), uuid.New()
	local := Identity{MasterPublicKey: []byte{1}}
	fake := &fakeStore{rows: map[uuid.UUID]store.UserIdentity{localUser: {UserID: localUser, MasterPublicKey: local.MasterPublicKey}}}
	remote := &fakeRemote{remote: map[uuid.UUID]Identity{remoteUser: {MasterPublicKey: []byte{7}}}}
	service := NewService(fake, clock.Fixed{Time: time.Now()}).WithRemote(remote)

	identity, err := service.Get(t.Context(), remoteUser)
	require.NoError(t, err)
	assert.Equal(t, []byte{7}, identity.MasterPublicKey)
	identity, err = service.Get(t.Context(), localUser)
	require.NoError(t, err)
	assert.Equal(t, []byte{1}, identity.MasterPublicKey)

	remote.err = errors.New("home down")
	_, err = service.Get(t.Context(), localUser)
	require.Error(t, err)
	assert.Equal(t, 3, remote.consults)
}
