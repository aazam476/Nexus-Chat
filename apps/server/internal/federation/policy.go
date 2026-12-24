package federation

import (
	"context"
	"slices"

	"github.com/aazam476/nexus-chat/apps/server/internal/instanceconfig"
)

// Policies reads the admin's federation policy.
type Policies interface {
	Federation(ctx context.Context) (instanceconfig.FederationPolicy, error)
}

// allowed reports whether the policy lets this instance talk to domain:
// never when closed or blocked, only listed domains in allowlist mode.
func allowed(policy instanceconfig.FederationPolicy, domain string) bool {
	switch {
	case policy.Mode == instanceconfig.FederationClosed, slices.Contains(policy.Blocked, domain):
		return false
	case policy.Mode == instanceconfig.FederationAllowlist:
		return slices.Contains(policy.Allowed, domain)
	default:
		return true
	}
}
