package voice

import (
	"context"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aazam476/nexus-chat/apps/server/internal/platform/clock"
)

type movingClock struct{ now time.Time }

func (moving *movingClock) Now() time.Time { return moving.now }

func TestTURNProbe(t *testing.T) {
	listener, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", "127.0.0.1:0")
	require.NoError(t, err)
	go func() {
		for {
			connection, err := listener.Accept()
			if err != nil {
				return
			}
			_ = connection.Close()
		}
	}()
	moving := &movingClock{now: fixtureTime}
	probe := NewTURNProbe(listener.Addr().String(), moving)

	assert.True(t, probe.TURNHealthy(context.Background()))
	require.NoError(t, listener.Close())
	assert.True(t, probe.TURNHealthy(context.Background()), "answers are reused for a while")
	moving.now = moving.now.Add(probeEvery)
	assert.False(t, probe.TURNHealthy(context.Background()))
}

func TestTURNProbeDialFailure(t *testing.T) {
	probe := NewTURNProbe("coturn:3479", clock.Fixed{Time: fixtureTime})
	probe.dial = func(context.Context, string, string) (net.Conn, error) { return nil, errors.New("refused") }

	assert.False(t, probe.TURNHealthy(context.Background()))
}

func TestLiveKitProxy(t *testing.T) {
	var seenPath, seenHost string
	upstream := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		seenPath, seenHost = request.URL.Path, request.Host
		writer.WriteHeader(http.StatusTeapot)
	}))
	defer upstream.Close()
	target, err := url.Parse(upstream.URL)
	require.NoError(t, err)
	proxy := LiveKitProxy(target)

	for path, want := range map[string]string{"/livekit/rtc/validate": "/rtc/validate", "/livekit": "/"} {
		recorder := httptest.NewRecorder()
		proxy.ServeHTTP(recorder, httptest.NewRequestWithContext(context.Background(), http.MethodGet, "http://instance"+path, nil))
		assert.Equal(t, http.StatusTeapot, recorder.Code)
		assert.Equal(t, want, seenPath)
		assert.Equal(t, target.Host, seenHost)
	}
}
