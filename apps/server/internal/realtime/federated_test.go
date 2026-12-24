package realtime

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aazam476/nexus-chat/apps/server/internal/platform/clock"
)

type forwarded struct {
	userIDs   []uuid.UUID
	eventType string
}

type recordingForwarder struct{ got []forwarded }

func (r *recordingForwarder) Forward(userIDs []uuid.UUID, eventType string, _ any) {
	r.got = append(r.got, forwarded{userIDs: userIDs, eventType: eventType})
}

func TestEventsForUsersNotConnectedHereAreForwarded(t *testing.T) {
	hub := NewHub(clock.Fixed{Time: time.Now()})
	away := uuid.New()
	hub.SendToUsers([]uuid.UUID{away}, TypeServerUpdate, nil)
	forwarder := &recordingForwarder{}
	hub.ForwardTo(forwarder)

	hub.SendToUsers([]uuid.UUID{away}, TypeServerUpdate, nil)
	hub.SendToUsers(nil, TypeServerUpdate, nil)
	hub.DeliverFederated([]uuid.UUID{away}, "other.example", TypeServerUpdate, json.RawMessage(`{}`))

	assert.Equal(t, []forwarded{{userIDs: []uuid.UUID{away}, eventType: TypeServerUpdate}}, forwarder.got)
}

func TestFederatedEventsReachDevicesTaggedWithTheirInstance(t *testing.T) {
	fixture := newGatewayFixture(t, time.Second)
	phone := fixture.dial(t)
	phone.identify(aliceToken)

	fixture.hub.DeliverFederated([]uuid.UUID{fixture.user.ID}, "other.example", TypeServerUpdate, json.RawMessage(`{"serverId":"s1"}`))

	frame := phone.receiveType(TypeFederatedEvent)
	var data federatedEventData
	require.NoError(t, json.Unmarshal(frame.Data, &data))
	assert.Equal(t, "other.example", data.Domain)
	assert.Equal(t, TypeServerUpdate, data.Type)
	assert.JSONEq(t, `{"serverId":"s1"}`, string(data.Data))
}
