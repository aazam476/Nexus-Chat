package keypackages

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aazam476/nexus-chat/apps/server/internal/keypackages/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/clock"
)

type fakeRemote struct {
	remote map[uuid.UUID][]Claimed
	err    error
}

func (fake *fakeRemote) RemoteKeyPackages(_ context.Context, userID uuid.UUID) ([]Claimed, bool, error) {
	claimed, found := fake.remote[userID]
	return claimed, found, fake.err
}

func TestRemoteUsersPackagesAreClaimedAtTheirHome(t *testing.T) {
	remoteUser, localUser, device := uuid.New(), uuid.New(), uuid.New()
	fake := &fakeStore{claimed: []store.Claimed{{SessionID: device, Data: []byte{1}}}}
	remote := &fakeRemote{remote: map[uuid.UUID][]Claimed{remoteUser: {{DeviceID: device, KeyPackage: []byte{9}}}}}
	service := NewService(fake, fakeLimiter{}, clock.Fixed{Time: time.Now()}).WithRemote(remote)

	claimed, err := service.ClaimAs(t.Context(), "instance:other.example", remoteUser)
	require.NoError(t, err)
	assert.Equal(t, []byte{9}, claimed[0].KeyPackage)
	claimed, err = service.ClaimAs(t.Context(), "someone", localUser)
	require.NoError(t, err)
	assert.Equal(t, []byte{1}, claimed[0].KeyPackage)

	remote.err = errors.New("home down")
	_, err = service.ClaimAs(t.Context(), "someone", localUser)
	require.Error(t, err)
	_, err = NewService(fake, fakeLimiter{deny: true}, clock.Fixed{}).ClaimAs(t.Context(), "someone", localUser)
	require.ErrorIs(t, err, ErrRateLimited)
}
