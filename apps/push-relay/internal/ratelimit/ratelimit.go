// Package ratelimit limits how often each key (a handle, an instance or an
// IP address) may do something, with a token bucket per key held in memory
// (docs/push-notifications.md §2.5).
//
// A token bucket holds up to Burst tokens and refills at Rate tokens per
// second; each action spends one. Start reading at [New] and [Limiter.Take].
package ratelimit

import (
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/aazam476/nexus-chat/apps/push-relay/internal/clock"
)

// Policy describes one limit.
type Policy struct {
	// Rate is the refill speed in tokens per second.
	Rate rate.Limit
	// Burst is the bucket size: how many actions may happen at once.
	Burst int
}

// Per returns a Policy allowing count actions per period on average, with
// bursts of up to burst.
func Per(period time.Duration, count int, burst int) Policy {
	return Policy{Rate: rate.Limit(float64(count) / period.Seconds()), Burst: burst}
}

type bucket struct {
	limiter  *rate.Limiter
	lastUsed time.Time
}

// Limiter applies a Policy separately to every key. It is safe for
// concurrent use.
type Limiter struct {
	policy Policy
	// idleTimeout is how long a key may go unused before its bucket is
	// forgotten. It is the time a bucket takes to refill completely, so
	// forgetting it changes nothing except freeing memory.
	idleTimeout time.Duration
	clock       clock.Clock
	mutex       sync.Mutex
	buckets     map[string]*bucket
	lastSweep   time.Time
}

// New returns a Limiter enforcing policy, reading time from clock.
func New(policy Policy, clock clock.Clock) *Limiter {
	refill := time.Duration(float64(policy.Burst) / float64(policy.Rate) * float64(time.Second))
	return &Limiter{
		policy: policy, idleTimeout: max(refill, time.Minute), clock: clock,
		buckets: map[string]*bucket{}, lastSweep: clock.Now(),
	}
}

// Take spends one token for key. When none is available it reports false
// and how long until one will be.
func (limiter *Limiter) Take(key string) (bool, time.Duration) {
	return limiter.TakeWith(key, limiter.policy)
}

// TakeWith is Take with a policy for this key that may differ from the
// Limiter's, such as an instance limit that grows with the instance. The
// key's bucket keeps its tokens when its policy changes.
func (limiter *Limiter) TakeWith(key string, policy Policy) (bool, time.Duration) {
	now := limiter.clock.Now()
	limiter.mutex.Lock()
	defer limiter.mutex.Unlock()

	limiter.sweep(now)
	entry, exists := limiter.buckets[key]
	if !exists {
		entry = &bucket{limiter: rate.NewLimiter(policy.Rate, policy.Burst)}
		limiter.buckets[key] = entry
	}
	if entry.limiter.Limit() != policy.Rate || entry.limiter.Burst() != policy.Burst {
		entry.limiter.SetLimitAt(now, policy.Rate)
		entry.limiter.SetBurstAt(now, policy.Burst)
	}
	entry.lastUsed = now
	reservation := entry.limiter.ReserveN(now, 1)
	if delay := reservation.DelayFrom(now); delay > 0 {
		reservation.CancelAt(now)
		return false, delay
	}
	return true, 0
}

// sweep forgets idle buckets. It runs inside Take at most once per
// idleTimeout, so no background goroutine is needed. The caller holds the
// mutex.
func (limiter *Limiter) sweep(now time.Time) {
	if now.Sub(limiter.lastSweep) < limiter.idleTimeout {
		return
	}
	for key, entry := range limiter.buckets {
		if now.Sub(entry.lastUsed) >= limiter.idleTimeout {
			delete(limiter.buckets, key)
		}
	}
	limiter.lastSweep = now
}

// trackedKeys returns how many keys currently have a bucket (for tests).
func (limiter *Limiter) trackedKeys() int {
	limiter.mutex.Lock()
	defer limiter.mutex.Unlock()
	return len(limiter.buckets)
}
