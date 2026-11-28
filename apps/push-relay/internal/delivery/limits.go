package delivery

import (
	"context"
	"sync"
	"time"

	"github.com/google/uuid"
	"golang.org/x/time/rate"

	"github.com/aazam476/nexus-chat/apps/push-relay/internal/clock"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/ratelimit"
)

// Push limits (docs/push-notifications.md §2.5). Each push in a batch
// counts once.
const (
	// instanceMinimumRate is the per-instance floor, in pushes per second.
	instanceMinimumRate = 20
	// handlesPerUnitRate: an instance gets one more push per second for
	// every 50 handles it has.
	handlesPerUnitRate = 50
	// instanceMaximumRate caps any one instance.
	instanceMaximumRate = 2000
	// instanceBurstFactor sets an instance's bucket to five seconds of
	// pushes.
	instanceBurstFactor = 5
	// countLifetime is how long an instance's handle count is reused before
	// it is counted again.
	countLifetime = time.Minute
)

// handleCounter counts an instance's handles; [Handles] satisfies it.
type handleCounter interface {
	CountForInstance(ctx context.Context, instanceID uuid.UUID) (int64, error)
}

type handleCount struct {
	handles   int64
	countedAt time.Time
}

// Limits applies the per-handle and per-instance push limits.
type Limits struct {
	perMinute *ratelimit.Limiter
	perHour   *ratelimit.Limiter
	instances *ratelimit.Limiter
	counter   handleCounter
	clock     clock.Clock
	mutex     sync.Mutex
	counts    map[uuid.UUID]handleCount
}

// NewLimits returns Limits with the documented defaults.
func NewLimits(counter handleCounter, clock clock.Clock) *Limits {
	return &Limits{
		perMinute: ratelimit.New(ratelimit.Per(time.Minute, 30, 10), clock),
		perHour:   ratelimit.New(ratelimit.Per(time.Hour, 600, 600), clock),
		instances: ratelimit.New(instancePolicy(0), clock),
		counter:   counter,
		clock:     clock,
		counts:    map[uuid.UUID]handleCount{},
	}
}

// Allow spends a token for the handle and the instance, and reports
// whether the push may go out and, if not, how long to wait.
func (limits *Limits) Allow(ctx context.Context, instanceID uuid.UUID, handleKey string) (bool, time.Duration) {
	if allowed, wait := limits.perMinute.Take(handleKey); !allowed {
		return false, wait
	}
	if allowed, wait := limits.perHour.Take(handleKey); !allowed {
		return false, wait
	}
	policy := instancePolicy(limits.handleCount(ctx, instanceID))
	return limits.instances.TakeWith(instanceID.String(), policy)
}

// instancePolicy is max(20, handles/50) pushes per second, capped at 2,000,
// with a burst of five seconds' worth.
func instancePolicy(handles int64) ratelimit.Policy {
	perSecond := min(max(instanceMinimumRate, handles/handlesPerUnitRate), instanceMaximumRate)
	return ratelimit.Policy{Rate: rate.Limit(perSecond), Burst: int(perSecond) * instanceBurstFactor}
}

// handleCount returns the instance's handle count, counting again at most
// once a minute. If counting fails the last count (or zero, the floor) is
// used, so a database hiccup never blocks pushes outright.
func (limits *Limits) handleCount(ctx context.Context, instanceID uuid.UUID) int64 {
	now := limits.clock.Now()
	limits.mutex.Lock()
	cached, found := limits.counts[instanceID]
	limits.mutex.Unlock()
	if found && now.Sub(cached.countedAt) < countLifetime {
		return cached.handles
	}
	counted, err := limits.counter.CountForInstance(ctx, instanceID)
	if err != nil {
		return cached.handles
	}
	limits.mutex.Lock()
	defer limits.mutex.Unlock()
	limits.forgetOld(now)
	limits.counts[instanceID] = handleCount{handles: counted, countedAt: now}
	return counted
}

// forgetOld drops counts nobody has refreshed for an hour, so instances
// that stop sending do not stay in memory. The caller holds the mutex.
func (limits *Limits) forgetOld(now time.Time) {
	for instanceID, cached := range limits.counts {
		if now.Sub(cached.countedAt) > time.Hour {
			delete(limits.counts, instanceID)
		}
	}
}
