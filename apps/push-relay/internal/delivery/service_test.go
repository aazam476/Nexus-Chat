package delivery

import (
	"context"
	"errors"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aazam476/nexus-chat/apps/push-relay/internal/handles"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/instances"
)

func TestDeliverGivesOneResultPerPushInOrder(t *testing.T) {
	fixture := newFixture(t)
	fixture.handles.add("h_mine", fixture.home.ID, handles.PlatformFCM)
	fixture.handles.add("h_theirs", fixture.other.ID, handles.PlatformFCM)
	fixture.handles.add("h_ios", fixture.home.ID, handles.PlatformAPNs)
	fixture.handles.add("h_dead", fixture.home.ID, handles.PlatformFCM)
	fixture.handles.add("h_flaky", fixture.home.ID, handles.PlatformFCM)
	fixture.handles.failures["h_broken"] = errors.New("database down")
	fixture.sender.answers["token-h_dead"] = ErrTokenRejected
	fixture.sender.answers["token-h_flaky"] = errors.New("HTTP 503")

	results := fixture.service.Deliver(context.Background(), fixture.home, []Push{
		{Handle: "h_mine", High: true, CollapseID: "c", TTL: time.Hour, Payload: []byte{1, 1}},
		{Handle: "h_theirs", Payload: []byte{1}},
		{Handle: "h_never", Payload: []byte{1}},
		{Handle: "h_mine", Payload: make([]byte, MaximumPayload+1)},
		{Handle: "h_ios", Payload: []byte{1}},
		{Handle: "h_dead", Payload: []byte{1}},
		{Handle: "h_flaky", Payload: []byte{1}},
		{Handle: "h_broken", Payload: []byte{1}},
	})

	assert.Equal(t, []Result{
		{}, {Error: ErrorHandleWrongInstance}, {Error: ErrorHandleUnknown}, {Error: ErrorPayloadTooLarge},
		{Error: ErrorDeliveryFailed}, {Error: ErrorHandleUnknown}, {Error: ErrorDeliveryFailed}, {Error: ErrorDeliveryFailed},
	}, results)
	assert.Contains(t, fixture.sender.messages, Message{
		Token: "token-h_mine", AppID: "chat.nexus.app", High: true, CollapseID: "c",
		Expiration: now.Add(time.Hour), Payload: []byte{1, 1},
	})
	assert.Equal(t, []string{"key-h_mine"}, fixture.handles.used)
	assert.Equal(t, []string{"token-h_dead"}, fixture.handles.rejected)
}

func TestABlockedInstanceSendsNothing(t *testing.T) {
	fixture := newFixture(t)
	fixture.handles.add("h_mine", fixture.home.ID, handles.PlatformFCM)
	blocked := fixture.home
	blocked.Block = &instances.Block{Kind: instances.BlockDomain, Value: "home.example", Reason: "spam"}

	results := fixture.service.Deliver(context.Background(), blocked, []Push{{Handle: "h_mine"}, {Handle: "h_x"}})

	assert.Equal(t, []Result{{Error: ErrorInstanceBlocked, Reason: "spam"}, {Error: ErrorInstanceBlocked, Reason: "spam"}}, results)
	assert.Empty(t, fixture.sender.messages)
}

func TestAHandleIsLimitedPerMinuteAndPerHour(t *testing.T) {
	fixture := newFixture(t)
	fixture.handles.add("h_busy", fixture.home.ID, handles.PlatformFCM)
	send := func() Result {
		return fixture.service.Deliver(context.Background(), fixture.home, []Push{{Handle: "h_busy"}})[0]
	}
	for index := range 10 {
		require.Equal(t, Result{}, send(), "push %d of the burst", index)
	}
	limited := send()
	assert.Equal(t, ErrorRateLimited, limited.Error)
	assert.Equal(t, 2*time.Second, limited.RetryAfter, "30 a minute is one every 2 s")

	sentInHour := map[int]int{}
	for second := 2; second <= 3*60*60; second += 2 {
		fixture.clock.advance(2 * time.Second)
		if send().Error == "" {
			sentInHour[(second-1)/3600]++
		}
	}
	assert.Equal(t, 600, sentInHour[2], "once the hourly burst is spent, 600 an hour")
}

func TestAnInstanceLimitGrowsWithItsHandles(t *testing.T) {
	fixture := newFixture(t)
	for index := range 300 {
		fixture.handles.add("h_"+strconv.Itoa(index), fixture.home.ID, handles.PlatformFCM)
	}
	pushes := make([]Push, 300)
	for index := range pushes {
		pushes[index] = Push{Handle: "h_" + strconv.Itoa(index)}
	}
	accepted := func(results []Result) int {
		count := 0
		for _, result := range results {
			if result.Error == "" {
				count++
			}
		}
		return count
	}

	assert.Equal(t, 100, accepted(fixture.service.Deliver(context.Background(), fixture.home, pushes)),
		"a small instance gets 20 a second with a burst of 100")

	fixture.handles.count = 10000
	fixture.clock.advance(countLifetime)
	assert.Equal(t, 300, accepted(fixture.service.Deliver(context.Background(), fixture.home, pushes)),
		"10,000 handles give 200 a second")
}

func TestInstancePolicy(t *testing.T) {
	tests := map[int64][2]int{0: {20, 100}, 999: {20, 100}, 5000: {100, 500}, 1_000_000: {2000, 10000}}
	for handles, want := range tests {
		policy := instancePolicy(handles)
		assert.Equal(t, want, [2]int{int(policy.Rate), policy.Burst}, handles)
	}
}

func TestCountingFailuresKeepTheLastCount(t *testing.T) {
	fixture := newFixture(t)
	limits := NewLimits(fixture.handles, fixture.clock)
	fixture.handles.count = 5000
	assert.Equal(t, int64(5000), limits.handleCount(context.Background(), fixture.home.ID))

	fixture.handles.count = 9000
	assert.Equal(t, int64(5000), limits.handleCount(context.Background(), fixture.home.ID), "cached for a minute")

	fixture.clock.advance(2 * time.Hour)
	fixture.handles.countErr = errors.New("database down")
	assert.Equal(t, int64(5000), limits.handleCount(context.Background(), fixture.home.ID))

	fixture.handles.countErr = nil
	fixture.handles.count = 0
	assert.Equal(t, int64(0), limits.handleCount(context.Background(), fixture.other.ID))
	assert.NotContains(t, limits.counts, fixture.home.ID, "counts unused for an hour are forgotten")
}
