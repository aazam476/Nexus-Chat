package remoteusers

import (
	"context"
	"errors"
	"net/http"
	"net/url"

	"github.com/google/uuid"

	"github.com/aazam476/nexus-chat/apps/server/internal/federation"
	"github.com/aazam476/nexus-chat/apps/server/internal/identities"
	"github.com/aazam476/nexus-chat/apps/server/internal/keypackages"
)

// Identity is a published identity on the federation API.
type Identity struct {
	MasterPublicKey      []byte `json:"master_public_key"`
	SelfSigningPublicKey []byte `json:"self_signing_public_key"`
	SelfSigningSignature []byte `json:"self_signing_signature"`
}

// KeyPackage is one claimed key package on the federation API.
type KeyPackage struct {
	DeviceID   uuid.UUID `json:"device_id"`
	KeyPackage []byte    `json:"key_package"`
	LastResort bool      `json:"last_resort"`
}

// RemoteIdentity fetches a remote user's identity from their home; found
// is false for this instance's own users. Devices check the identity
// against its master key, so the home instance cannot swap it unnoticed.
func (service *Service) RemoteIdentity(ctx context.Context, userID uuid.UUID) (identities.Identity, bool, error) {
	home, remote, err := service.HomeOf(ctx, userID)
	if err != nil || !remote {
		return identities.Identity{}, remote, err
	}
	var identity Identity
	err = service.get(ctx, home, "/identity", &identity)
	if errors.Is(err, ErrNotFound) {
		return identities.Identity{}, true, identities.ErrNotFound
	}
	if err != nil {
		return identities.Identity{}, true, err
	}
	return identities.Identity{
		MasterPublicKey: identity.MasterPublicKey, SelfSigningPublicKey: identity.SelfSigningPublicKey,
		SelfSigningSignature: identity.SelfSigningSignature,
	}, true, nil
}

// RemoteKeyPackages claims a remote user's key packages from their home;
// found is false for this instance's own users.
func (service *Service) RemoteKeyPackages(ctx context.Context, userID uuid.UUID) ([]keypackages.Claimed, bool, error) {
	home, remote, err := service.HomeOf(ctx, userID)
	if err != nil || !remote {
		return nil, remote, err
	}
	var packages []KeyPackage
	request := federation.Request{Method: http.MethodPost, Path: "/users/" + url.PathEscape(home.Name) + "/key-packages:claim"}
	err = service.call(ctx, home, request, &packages)
	if errors.Is(err, ErrNotFound) {
		return nil, true, nil // no such user there: nothing to claim
	}
	if err != nil {
		return nil, true, err
	}
	claimed := make([]keypackages.Claimed, 0, len(packages))
	for _, item := range packages {
		claimed = append(claimed, keypackages.Claimed{DeviceID: item.DeviceID, KeyPackage: item.KeyPackage, LastResort: item.LastResort})
	}
	return claimed, true, nil
}
