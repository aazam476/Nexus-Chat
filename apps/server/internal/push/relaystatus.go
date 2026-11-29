package push

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/aazam476/nexus-chat/apps/server/internal/instanceconfig"
)

// Relay states shown in the Admin panel.
const (
	RelayNotUsed       = "not_used"
	RelayNotConfigured = "not_configured"
	RelayPending       = "pending"
	RelayRegistered    = "registered"
	RelayBlocked       = "blocked"
	RelayFailing       = "failing"
)

// RelayStatus is the relay's last answer, for the Admin panel.
type RelayStatus struct {
	State     string
	URL       string
	Reason    string
	CheckedAt *time.Time
}

// relayState remembers the last registration result in memory; it is
// rebuilt by registering again after a restart.
type relayState struct {
	mutex     sync.Mutex
	state     string
	reason    string
	checkedAt time.Time
}

func (state *relayState) set(name string, reason string, now time.Time) {
	state.mutex.Lock()
	defer state.mutex.Unlock()
	state.state, state.reason, state.checkedAt = name, reason, now
}

func (state *relayState) get() (string, string, time.Time) {
	state.mutex.Lock()
	defer state.mutex.Unlock()
	return state.state, state.reason, state.checkedAt
}

// relayDomain returns the domain to register with the relay, or "" when
// the relay is not to be used: another mode, no relay configured, or no
// domain yet (spec §3.4: the official relay needs DOMAIN).
func (service *Service) relayDomain(ctx context.Context) (string, error) {
	mode, err := service.dependencies.Settings.PushMode(ctx)
	if err != nil || mode != instanceconfig.PushOfficial || service.dependencies.Relay == nil {
		return "", err
	}
	return service.dependencies.Settings.Domain(ctx)
}

// EnsureRegistered registers the instance's push key with the relay when
// the relay is in use, and records the answer.
func (service *Service) EnsureRegistered(ctx context.Context) {
	domain, err := service.relayDomain(ctx)
	if err != nil || domain == "" {
		service.logIf(ctx, "checking the push relay settings", err)
		return
	}
	now := service.dependencies.Clock.Now()
	err = service.dependencies.Relay.Register(ctx, domain, now)
	var refused *RefusedError
	switch {
	case err == nil:
		service.relayState.set(RelayRegistered, "", now)
	case errors.As(err, &refused) && refused.Code == "instance_blocked":
		service.relayState.set(RelayBlocked, refused.Reason, now)
	default:
		service.relayState.set(RelayFailing, err.Error(), now)
		service.logIf(ctx, "registering with the push relay", err)
	}
}

// Relay reports how the relay is being used, for the Admin panel.
func (service *Service) Relay(ctx context.Context) (RelayStatus, error) {
	mode, err := service.dependencies.Settings.PushMode(ctx)
	if err != nil {
		return RelayStatus{}, err
	}
	status := RelayStatus{URL: service.dependencies.RelayURL}
	if mode != instanceconfig.PushOfficial {
		status.State = RelayNotUsed
		return status, nil
	}
	domain, err := service.relayDomain(ctx)
	if err != nil {
		return RelayStatus{}, err
	}
	if domain == "" {
		status.State = RelayNotConfigured
		return status, nil
	}
	state, reason, checkedAt := service.relayState.get()
	status.State, status.Reason = state, reason
	if state == "" {
		status.State = RelayPending
	} else {
		status.CheckedAt = &checkedAt
	}
	return status, nil
}

// SetMode changes the push mode. Leaving the official relay deletes the
// devices' relay registrations, which queues their handles for deletion at
// the relay; choosing it registers the instance right away.
func (service *Service) SetMode(ctx context.Context, mode string) error {
	if err := service.dependencies.Settings.SetPushMode(ctx, mode); err != nil {
		return err
	}
	if mode != instanceconfig.PushOfficial {
		return wrap("removing relay registrations", service.queries.DeleteRelayRegistrations(ctx))
	}
	service.EnsureRegistered(ctx)
	return nil
}
