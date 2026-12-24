package voice

import (
	"context"
	"net"
	"sync"
	"time"

	"github.com/aazam476/nexus-chat/apps/server/internal/platform/clock"
)

const (
	// probeEvery is how long a TURN health answer is reused.
	probeEvery = 30 * time.Second
	// probeTimeout bounds one probe.
	probeTimeout = 2 * time.Second
)

// TURNProbe checks coturn answers by opening a TCP connection to it. A
// mesh needs coturn to cross most NATs, so when it is down every room uses
// LiveKit (ADR 0009).
type TURNProbe struct {
	address string
	clock   clock.Clock
	dial    func(ctx context.Context, network string, address string) (net.Conn, error)

	mutex   sync.Mutex
	checked time.Time
	healthy bool
}

// NewTURNProbe returns a probe for coturn at host:port.
func NewTURNProbe(address string, clock clock.Clock) *TURNProbe {
	dialer := &net.Dialer{Timeout: probeTimeout}
	return &TURNProbe{address: address, clock: clock, dial: dialer.DialContext}
}

// TURNHealthy reports whether coturn answered within the last probe.
func (probe *TURNProbe) TURNHealthy(ctx context.Context) bool {
	probe.mutex.Lock()
	defer probe.mutex.Unlock()
	now := probe.clock.Now()
	if !probe.checked.IsZero() && now.Sub(probe.checked) < probeEvery {
		return probe.healthy
	}
	ctx, cancel := context.WithTimeout(ctx, probeTimeout)
	defer cancel()
	connection, err := probe.dial(ctx, "tcp", probe.address)
	probe.healthy = err == nil
	probe.checked = now
	if connection != nil {
		_ = connection.Close() // only reachability matters
	}
	return probe.healthy
}
