package voice

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/aazam476/nexus-chat/apps/server/internal/platform/clock"
)

// people are the fixture's users: people[0] moderates, the rest are members.
// people are in ID order, which is the order a room lists people who
// joined at the same moment, as everyone in the fixture's fixed clock does.
var people = func() []uuid.UUID {
	ids := make([]uuid.UUID, 8)
	for index := range ids {
		ids[index] = uuid.MustParse(fmt.Sprintf("0195f0e0-0000-7000-8000-%012d", index+1))
	}
	return ids
}()

var (
	testServer   = uuid.New()
	otherServer  = uuid.New()
	lounge       = RoomID{Kind: KindChannel, ID: uuid.New()}
	stage        = RoomID{Kind: KindChannel, ID: uuid.New()}
	elsewhere    = RoomID{Kind: KindChannel, ID: uuid.New()}
	conversation = RoomID{Kind: KindConversation, ID: uuid.New()}
	errBroken    = errors.New("broken")
)

// fakeChannels gives everyone a full grant in lounge and stage, except
// where a test changes grants. people[0] may also moderate.
type fakeChannels struct {
	mutex   sync.Mutex
	grants  map[uuid.UUID]map[uuid.UUID]ChannelGrant
	members error
}

func newFakeChannels() *fakeChannels {
	channels := &fakeChannels{grants: map[uuid.UUID]map[uuid.UUID]ChannelGrant{}}
	for _, room := range []RoomID{lounge, stage, elsewhere} {
		channels.grants[room.ID] = map[uuid.UUID]ChannelGrant{}
		server := testServer
		if room == elsewhere {
			server = otherServer
		}
		for index, person := range people {
			grant := ChannelGrant{ServerID: server, Connect: true, Speak: true, Video: true, Screen: true}
			if index == 0 {
				grant.Mute, grant.Deafen, grant.Move = true, true, true
			}
			channels.grants[room.ID][person] = grant
		}
	}
	return channels
}

func (channels *fakeChannels) set(room RoomID, user uuid.UUID, change func(*ChannelGrant)) {
	channels.mutex.Lock()
	defer channels.mutex.Unlock()
	grant := channels.grants[room.ID][user]
	change(&grant)
	channels.grants[room.ID][user] = grant
}

func (channels *fakeChannels) VoiceChannel(_ context.Context, channelID uuid.UUID, userID uuid.UUID) (ChannelGrant, error) {
	channels.mutex.Lock()
	defer channels.mutex.Unlock()
	grant, found := channels.grants[channelID][userID]
	if !found {
		return ChannelGrant{}, ErrNotFound
	}
	return grant, nil
}

func (channels *fakeChannels) ServerMemberIDs(context.Context, uuid.UUID) ([]uuid.UUID, error) {
	return people, channels.members
}

type fakeConversations struct{ members []uuid.UUID }

func (conversations fakeConversations) MemberIDs(_ context.Context, id uuid.UUID) ([]uuid.UUID, error) {
	if id != conversation.ID {
		return nil, ErrNotFound
	}
	return conversations.members, nil
}

type sentState struct {
	audience []uuid.UUID
	room     Snapshot
}

type sentTransport struct {
	participants []uuid.UUID
	room         RoomID
	transport    string
}

type sentMove struct {
	user uuid.UUID
	room RoomID
}

type fakeNotifier struct {
	mutex      sync.Mutex
	states     []sentState
	transports []sentTransport
	signals    map[uuid.UUID][]Signal
	moves      []sentMove
}

func (notifier *fakeNotifier) VoiceStateChanged(_ context.Context, audience []uuid.UUID, room Snapshot) {
	notifier.mutex.Lock()
	defer notifier.mutex.Unlock()
	notifier.states = append(notifier.states, sentState{audience: audience, room: room})
}

func (notifier *fakeNotifier) VoiceTransportChanged(_ context.Context, participants []uuid.UUID, room RoomID, transport string) {
	notifier.mutex.Lock()
	defer notifier.mutex.Unlock()
	notifier.transports = append(notifier.transports, sentTransport{participants: participants, room: room, transport: transport})
}

func (notifier *fakeNotifier) VoiceSignal(_ context.Context, to uuid.UUID, signal Signal) {
	notifier.mutex.Lock()
	defer notifier.mutex.Unlock()
	if notifier.signals == nil {
		notifier.signals = map[uuid.UUID][]Signal{}
	}
	notifier.signals[to] = append(notifier.signals[to], signal)
}

func (notifier *fakeNotifier) VoiceMoved(_ context.Context, userID uuid.UUID, room RoomID) {
	notifier.mutex.Lock()
	defer notifier.mutex.Unlock()
	notifier.moves = append(notifier.moves, sentMove{user: userID, room: room})
}

func (notifier *fakeNotifier) lastState() sentState {
	notifier.mutex.Lock()
	defer notifier.mutex.Unlock()
	return notifier.states[len(notifier.states)-1]
}

type fakeSettings struct {
	mode string
	cap  int
	err  error
}

func (settings *fakeSettings) VoiceSettings(context.Context) (string, int, error) {
	return settings.mode, settings.cap, settings.err
}

type fakeTURN struct{ healthy bool }

func (turn *fakeTURN) TURNHealthy(context.Context) bool { return turn.healthy }

type fixture struct {
	service  *Service
	channels *fakeChannels
	notifier *fakeNotifier
	settings *fakeSettings
	turn     *fakeTURN
}

var fixtureTime = time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)

func newFixture(t *testing.T) *fixture {
	t.Helper()
	built := &fixture{
		channels: newFakeChannels(),
		notifier: &fakeNotifier{},
		settings: &fakeSettings{mode: ModeAuto, cap: 4},
		turn:     &fakeTURN{healthy: true},
	}
	built.service = NewService(Dependencies{
		Channels:      built.channels,
		Conversations: fakeConversations{members: people[:3]},
		Notifier:      built.notifier,
		Settings:      built.settings,
		TURN:          built.turn,
		Secrets:       testSecrets,
		Clock:         clock.Fixed{Time: fixtureTime},
	})
	return built
}

// joinAll puts people[from:to] in the room, failing the test on errors.
func (built *fixture) joinAll(t *testing.T, room RoomID, from int, to int) {
	t.Helper()
	for _, person := range people[from:to] {
		if _, err := built.service.Join(context.Background(), room, person); err != nil {
			t.Fatalf("join: %v", err)
		}
	}
}
