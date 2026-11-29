package instanceconfig

import (
	"context"
	"errors"
	"slices"
)

// Push modes (spec §4.10, chosen in the setup wizard or Admin panel).
const (
	// PushOfficial sends the store apps' notifications through the push
	// relay, and browsers' through Web Push. It is the default.
	PushOfficial = "official"
	// PushSelfHosted uses only Web Push: browsers, and Android with a
	// UnifiedPush distributor. Nothing goes to a relay.
	PushSelfHosted = "self_hosted"
	// PushOff sends no notifications.
	PushOff = "off"
)

// ErrInvalidPushMode means a mode other than official, self_hosted or off.
var ErrInvalidPushMode = errors.New(`push is "official", "self_hosted" or "off"`)

// PushMode returns how the instance sends notifications.
func (service *Service) PushMode(ctx context.Context) (string, error) {
	mode := PushOfficial
	_, err := service.Load(ctx, KeyPushMode, &mode)
	return mode, err
}

// SetPushMode changes how the instance sends notifications.
func (service *Service) SetPushMode(ctx context.Context, mode string) error {
	if !slices.Contains([]string{PushOfficial, PushSelfHosted, PushOff}, mode) {
		return ErrInvalidPushMode
	}
	return service.Save(ctx, KeyPushMode, mode)
}
