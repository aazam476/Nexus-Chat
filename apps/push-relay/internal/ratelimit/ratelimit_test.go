package ratelimit

import (
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// manualClock is a clock the test moves forward by hand.
type manualClock struct {
	mutex sync.Mutex
	now   time.Time
}

func (manual *manualClock) Now() time.Time {
	manual.mutex.Lock()
	defer manual.mutex.Unlock()
	return manual.now
}

func (manual *manualClock) advance(duration time.Duration) {
	manual.mutex.Lock()
	defer manual.mutex.Unlock()
	manual.now = manual.now.Add(duration)
}

func newClock() *manualClock {
	return &manualClock{now: time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC)}
}

func TestTakesBurstThenRefillsAndSaysHowLong(t *testing.T) {
	clock := newClock()
	limiter := New(Per(time.Minute, 6, 3), clock) // one token every 10 s

	for range 3 {
		allowed, _ := limiter.Take("a")
		assert.True(t, allowed)
	}
	allowed, wait := limiter.Take("a")
	assert.False(t, allowed, "burst of 3 is used up")
	assert.Equal(t, 10*time.Second, wait)

	clock.advance(4 * time.Second)
	_, wait = limiter.Take("a")
	assert.InDelta(t, 6*time.Second, wait, float64(time.Millisecond), "a refused take spends nothing")
	clock.advance(6 * time.Second)
	allowed, _ = limiter.Take("a")
	assert.True(t, allowed)
}

func TestKeysAreIndependent(t *testing.T) {
	limiter := New(Per(time.Minute, 1, 1), newClock())

	first, _ := limiter.Take("a")
	second, _ := limiter.Take("a")
	other, _ := limiter.Take("b")

	assert.True(t, first)
	assert.False(t, second)
	assert.True(t, other)
}

func TestTakeWithChangesAKeysPolicy(t *testing.T) {
	limiter := New(Per(time.Second, 1, 1), newClock())
	allowed, _ := limiter.TakeWith("instance", Policy{Rate: 1, Burst: 1})
	assert.True(t, allowed)
	allowed, _ = limiter.TakeWith("instance", Policy{Rate: 1, Burst: 1})
	assert.False(t, allowed)

	// A bigger policy refills faster from now on; the tokens already in
	// the bucket stay as they were.
	bigger := Policy{Rate: 100, Burst: 500}
	allowed, _ = limiter.TakeWith("instance", bigger)
	assert.False(t, allowed)
	limiter.clock.(*manualClock).advance(time.Second)
	for range 100 {
		allowed, _ = limiter.TakeWith("instance", bigger)
		assert.True(t, allowed, "the instance grew, so its limit did")
	}
}

func TestIdleKeysAreForgotten(t *testing.T) {
	clock := newClock()
	limiter := New(Per(time.Minute, 60, 10), clock)
	for index := range 5 {
		limiter.Take(strconv.Itoa(index))
	}
	assert.Equal(t, 5, limiter.trackedKeys())

	clock.advance(30 * time.Second)
	limiter.Take("fresh")
	assert.Equal(t, 6, limiter.trackedKeys(), "nothing is idle long enough yet")

	clock.advance(time.Minute)
	limiter.Take("fresh")
	assert.Equal(t, 1, limiter.trackedKeys())
}
