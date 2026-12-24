package social

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	accountsstore "github.com/aazam476/nexus-chat/apps/server/internal/accounts/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/api"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/clock"
)

// toldAction is one action told to another instance.
type toldAction struct {
	me, other uuid.UUID
	action    string
}

// peerInstance stands in for other instances: remote holds the accounts
// of their users here, by address.
type peerInstance struct {
	remote map[string]uuid.UUID
	told   []toldAction
	// answers is what their instance answers, by action; an accepted
	// request answers outgoing unless set.
	answers map[string]Told
	refuse  map[string]error
	// dms is what their instance answers when asked about a DM.
	dms error
	// askedDM is who asked about a DM with whom.
	askedDM []toldAction
}

func (peers *peerInstance) MayMessage(_ context.Context, me, other uuid.UUID) (bool, error) {
	for _, id := range peers.remote {
		if id == other {
			peers.askedDM = append(peers.askedDM, toldAction{me: me, other: other, action: "dm"})
			return true, peers.dms
		}
	}
	return false, nil
}

func (peers *peerInstance) Find(_ context.Context, domain, name string) (uuid.UUID, error) {
	id, found := peers.remote[name+"@"+domain]
	if !found {
		return uuid.Nil, ErrUserNotFound
	}
	return id, nil
}

func (peers *peerInstance) Tell(_ context.Context, me, other uuid.UUID, action string) (Told, error) {
	isRemote := false
	for _, id := range peers.remote {
		isRemote = isRemote || id == other
	}
	if !isRemote {
		return Told{}, nil
	}
	peers.told = append(peers.told, toldAction{me: me, other: other, action: action})
	if err := peers.refuse[action]; err != nil {
		return Told{}, err
	}
	if answer, set := peers.answers[action]; set {
		return answer, nil
	}
	return Told{Remote: true, Relationship: RelationshipOutgoing}, nil
}

// federated is a fixture whose grace@other.example is another instance's user.
func federated(t *testing.T) (fixture, *Service, *peerInstance, uuid.UUID, uuid.UUID) {
	t.Helper()
	f := newFixture(t, NoServers{})
	ada := f.user(t, "ada")
	remote, err := f.accounts.UpsertRemoteUser(t.Context(), accountsstore.UpsertRemoteUserParams{
		ID: uuid.New(), Username: "grace", HomeDomain: "other.example", DisplayName: "Grace", Email: "grace@remote.invalid", Now: now,
	})
	require.NoError(t, err)
	grace := remote.ID
	peers := &peerInstance{remote: map[string]uuid.UUID{"grace@other.example": grace}, refuse: map[string]error{}, answers: map[string]Told{}}
	service := NewService(Dependencies{
		Store: f.queries, Notifier: f.notices, Servers: NoServers{}, Limiter: limiter{}, Clock: clock.Fixed{Time: now}, Peers: peers,
	})
	return f, service, peers, ada, grace
}

func TestARequestToAnotherInstancesUserIsToldThere(t *testing.T) {
	f, service, peers, ada, grace := federated(t)
	// Here grace's account takes no requests; her own instance decides.
	require.NoError(t, service.SetPrivacy(t.Context(), grace, Privacy{WhoCanDirectMessage: "friends", WhoCanFriendRequest: "nobody"}))

	relationship, other, err := service.SendRequest(t.Context(), ada, "@grace@other.example")
	require.NoError(t, err)
	assert.Equal(t, RelationshipOutgoing, relationship)
	assert.Equal(t, grace, other)
	assert.Equal(t, []toldAction{{ada, grace, ActionRequest}}, peers.told)
	pending, err := service.ListFriends(t.Context(), ada)
	require.NoError(t, err)
	require.Len(t, pending.Outgoing, 1)
	f.notices.take()

	require.NoError(t, service.DeleteRequest(t.Context(), ada, grace))
	assert.Equal(t, ActionDelete, peers.told[1].action)
	_, _, err = service.SendRequest(t.Context(), ada, "nobody@other.example")
	require.ErrorIs(t, err, ErrUserNotFound)
}

func TestWhatTheirInstanceRefusesIsNotDoneHere(t *testing.T) {
	_, service, peers, ada, _ := federated(t)
	peers.refuse[ActionRequest] = ErrNotAllowed

	_, _, err := service.SendRequest(t.Context(), ada, "grace@other.example")
	require.ErrorIs(t, err, ErrNotAllowed)
	pending, err := service.ListFriends(t.Context(), ada)
	require.NoError(t, err)
	assert.Empty(t, pending.Outgoing, "nothing is stored when their instance refuses")

	peers.refuse[ActionRequest] = ErrPeerUnreachable
	_, _, err = service.SendRequest(t.Context(), ada, "grace@other.example")
	require.ErrorIs(t, err, ErrPeerUnreachable)
}

func TestTheirInstanceCanMakeAFriendshipOfARequestThatDidNotReachHere(t *testing.T) {
	f, service, peers, ada, grace := federated(t)
	peers.answers[ActionRequest] = Told{Remote: true, Relationship: RelationshipFriend}

	relationship, _, err := service.SendRequest(t.Context(), ada, "grace@other.example")
	require.NoError(t, err)
	assert.Equal(t, RelationshipFriend, relationship)
	assert.Equal(t, []notice{{ada, grace, RelationshipFriend}, {grace, ada, RelationshipFriend}}, f.notices.take())
	friends, err := service.ListFriends(t.Context(), ada)
	require.NoError(t, err)
	assert.Len(t, friends.Friends, 1)
}

func TestAcceptingAndEndingAreToldFirst(t *testing.T) {
	_, service, peers, ada, grace := federated(t)
	// grace's instance told this one of her request.
	_, err := service.Apply(t.Context(), grace, ada, ActionRequest)
	require.NoError(t, err)
	assert.Empty(t, peers.told, "what their instance told is not told back")

	peers.refuse[ActionAccept] = ErrPeerUnreachable
	require.ErrorIs(t, service.Accept(t.Context(), ada, grace), ErrPeerUnreachable)
	pending, err := service.ListFriends(t.Context(), ada)
	require.NoError(t, err)
	assert.Len(t, pending.Incoming, 1, "the request waits until their instance hears of the accept")

	peers.refuse[ActionAccept] = ErrNotFound
	require.ErrorIs(t, service.Accept(t.Context(), ada, grace), ErrNotFound, "an accept needs their request")
	delete(peers.refuse, ActionAccept)
	require.NoError(t, service.Accept(t.Context(), ada, grace))

	peers.refuse[ActionRemove] = ErrNotFound
	require.NoError(t, service.RemoveFriend(t.Context(), ada, grace), "what is already gone there ends here too")
	require.ErrorIs(t, service.RemoveFriend(t.Context(), ada, grace), ErrNotFound)
	assert.Equal(t, []string{ActionAccept, ActionAccept, ActionAccept, ActionRemove}, actions(peers.told))
}

func TestBlocksHoldWhetherOrNotTheirInstanceHears(t *testing.T) {
	_, service, peers, ada, grace := federated(t)
	peers.refuse[ActionBlock] = ErrPeerUnreachable
	peers.refuse[ActionUnblock] = ErrPeerUnreachable

	require.NoError(t, service.Block(t.Context(), ada, grace))
	blocked, err := service.Blocked(t.Context(), ada, grace)
	require.NoError(t, err)
	assert.True(t, blocked)
	require.NoError(t, service.Unblock(t.Context(), ada, grace))
	assert.Equal(t, []string{ActionBlock, ActionUnblock}, actions(peers.told))
}

func TestAppliedActions(t *testing.T) {
	_, service, _, ada, grace := federated(t)
	for _, step := range []struct{ action, relationship string }{
		{ActionRequest, RelationshipOutgoing}, {ActionDelete, RelationshipNone}, {ActionRequest, RelationshipOutgoing},
		{ActionBlock, RelationshipBlocked}, {ActionUnblock, RelationshipNone},
	} {
		relationship, err := service.Apply(t.Context(), grace, ada, step.action)
		require.NoError(t, err, step.action)
		assert.Equal(t, step.relationship, relationship, step.action)
	}
	_, err := service.Apply(t.Context(), grace, ada, ActionAccept)
	require.ErrorIs(t, err, ErrNotFound)
	_, err = service.Apply(t.Context(), grace, ada, ActionRemove)
	require.ErrorIs(t, err, ErrNotFound)
	_, err = service.Apply(t.Context(), grace, ada, "befriend")
	require.ErrorIs(t, err, ErrUnknownAction)

	limited := NewService(Dependencies{Store: service.dependencies.Store, Notifier: &recorder{}, Servers: NoServers{}, Limiter: limiter{deny: true}, Clock: clock.Fixed{Time: now}})
	_, err = limited.Apply(t.Context(), grace, ada, ActionRequest)
	require.ErrorIs(t, err, ErrRateLimited)
}

func TestAnInstanceWithoutPeersFindsOnlyItsOwnUsers(t *testing.T) {
	f := newFixture(t, NoServers{})
	ada := f.user(t, "ada")
	_, _, err := f.service.SendRequest(t.Context(), ada, "grace@other.example")
	require.ErrorIs(t, err, ErrUserNotFound)
	_, _, err = f.service.SendRequest(t.Context(), ada, "grace@")
	require.ErrorIs(t, err, ErrUserNotFound)
	require.NotErrorIs(t, err, ErrPeerUnreachable)
}

func actions(told []toldAction) []string {
	names := make([]string, 0, len(told))
	for _, each := range told {
		names = append(names, each.action)
	}
	return names
}

func TestTheAPIAnswersWhenTheirInstanceDoesNotAnswer(t *testing.T) {
	_, service, peers, ada, grace := federated(t)
	handler := NewHandler(service)
	_, err := service.Apply(t.Context(), grace, ada, ActionRequest)
	require.NoError(t, err)
	for _, action := range []string{ActionAccept, ActionDelete, ActionRemove} {
		peers.refuse[action] = ErrPeerUnreachable
	}

	accepted, err := handler.AcceptFriendRequest(as(t, ada), api.AcceptFriendRequestRequestObject{UserId: grace})
	require.NoError(t, err)
	assert.IsType(t, api.AcceptFriendRequest502JSONResponse{}, accepted)
	declined, err := handler.DeleteFriendRequest(as(t, ada), api.DeleteFriendRequestRequestObject{UserId: grace})
	require.NoError(t, err)
	assert.IsType(t, api.DeleteFriendRequest502JSONResponse{}, declined)

	delete(peers.refuse, ActionAccept)
	require.NoError(t, service.Accept(t.Context(), ada, grace))
	removed, err := handler.RemoveFriend(as(t, ada), api.RemoveFriendRequestObject{UserId: grace})
	require.NoError(t, err)
	assert.IsType(t, api.RemoveFriend502JSONResponse{}, removed)

	_, service, peers, ada, _ = federated(t)
	peers.refuse[ActionRequest] = ErrPeerUnreachable
	sent, err := NewHandler(service).SendFriendRequest(as(t, ada), api.SendFriendRequestRequestObject{
		Body: &api.SendFriendRequestJSONRequestBody{Username: "grace@other.example"},
	})
	require.NoError(t, err)
	assert.IsType(t, api.SendFriendRequest502JSONResponse{}, sent)
}

func TestTheirInstanceDecidesWhoMayStartADMWithTheirUser(t *testing.T) {
	_, service, peers, ada, grace := federated(t)
	// Here grace's account takes DMs from friends only; her instance decides.
	allowed, err := service.CanDirectMessage(t.Context(), ada, grace)
	require.NoError(t, err)
	assert.True(t, allowed)
	assert.Equal(t, []toldAction{{ada, grace, "dm"}}, peers.askedDM)

	peers.dms = ErrNotAllowed
	allowed, err = service.CanDirectMessage(t.Context(), ada, grace)
	require.NoError(t, err)
	assert.False(t, allowed)
	peers.dms = ErrPeerUnreachable
	_, err = service.CanDirectMessage(t.Context(), ada, grace)
	require.ErrorIs(t, err, ErrPeerUnreachable)

	peers.dms = nil
	require.NoError(t, service.Block(t.Context(), ada, grace))
	allowed, err = service.CanDirectMessage(t.Context(), ada, grace)
	require.NoError(t, err)
	assert.False(t, allowed, "a block here holds whatever their instance says")
	assert.Len(t, peers.askedDM, 3, "a blocked DM is not asked about")

	// Their instance asks this one about its own users: settings here apply.
	allowed, err = service.CanDirectMessage(t.Context(), grace, ada)
	require.NoError(t, err)
	assert.False(t, allowed)
	assert.Len(t, peers.askedDM, 3)
}
