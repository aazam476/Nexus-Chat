package voice

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aazam476/nexus-chat/apps/server/internal/accounts/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/api"
	"github.com/aazam476/nexus-chat/apps/server/internal/auth/session"
	"github.com/aazam476/nexus-chat/apps/server/internal/instanceconfig"
)

type fakeAdminSettings struct {
	policy instanceconfig.VoicePolicy
	err    error
}

func (settings *fakeAdminSettings) Voice(context.Context) (instanceconfig.VoicePolicy, error) {
	return settings.policy, settings.err
}

func (settings *fakeAdminSettings) SetVoice(_ context.Context, policy instanceconfig.VoicePolicy) error {
	if settings.err != nil {
		return settings.err
	}
	if policy.Mode == "loud" {
		return instanceconfig.ErrInvalidVoice
	}
	settings.policy = policy
	return nil
}

// fakeUsers makes people[0] the only instance admin.
type fakeUsers struct{ err error }

func (users fakeUsers) GetUserByID(_ context.Context, id uuid.UUID) (store.User, error) {
	return store.User{ID: id, IsInstanceAdmin: id == people[0]}, users.err
}

func as(user uuid.UUID) context.Context {
	return session.WithPrincipal(context.Background(), session.Principal{UserID: user, SessionID: uuid.New()})
}

func (built *fixture) handler(settings AdminSettings, users fakeUsers) *Handler {
	return NewHandler(built.service, settings, users)
}

func TestJoinVoiceOverHTTP(t *testing.T) {
	built := newFixture(t)
	handler := built.handler(&fakeAdminSettings{}, fakeUsers{})

	response, err := handler.JoinVoice(as(people[1]), api.JoinVoiceRequestObject{Body: &api.VoiceJoin{Room: lounge.String()}})
	require.NoError(t, err)
	joined, ok := response.(api.JoinVoice200JSONResponse)
	require.True(t, ok)
	assert.Equal(t, lounge.String(), joined.Room.Room)
	require.NotNil(t, joined.Turn)
	assert.Equal(t, CoturnPort, joined.Turn.Port)
	assert.Nil(t, joined.LiveKit)
	assert.Equal(t, api.VoicePermissions{Speak: true, Video: true, Screen: true}, joined.May)

	built.settings.mode = ModeSFU
	response, err = handler.JoinVoice(as(people[2]), api.JoinVoiceRequestObject{Body: &api.VoiceJoin{Room: stage.String()}})
	require.NoError(t, err)
	onLiveKit := response.(api.JoinVoice200JSONResponse) //nolint:forcetypeassert // the test fails on a panic too
	require.NotNil(t, onLiveKit.LiveKit)
	assert.Equal(t, LiveKitPath, onLiveKit.LiveKit.Path)
	assert.Equal(t, api.VoiceTransport(TransportSFU), *onLiveKit.Room.Transport)
}

func TestJoinVoiceRefusals(t *testing.T) {
	built := newFixture(t)
	handler := built.handler(&fakeAdminSettings{}, fakeUsers{})
	built.channels.set(stage, people[1], func(grant *ChannelGrant) { grant.Connect = false })
	built.settings.mode = ModeP2P
	built.settings.cap = 2
	built.joinAll(t, lounge, 2, 4)
	join := func(room string) api.JoinVoiceResponseObject {
		response, err := handler.JoinVoice(as(people[1]), api.JoinVoiceRequestObject{Body: &api.VoiceJoin{Room: room}})
		require.NoError(t, err)
		return response
	}

	assert.IsType(t, api.JoinVoice400JSONResponse{}, join("lounge"))
	assert.IsType(t, api.JoinVoice403JSONResponse{}, join(stage.String()))
	assert.IsType(t, api.JoinVoice404JSONResponse{}, join(RoomID{Kind: KindChannel, ID: uuid.New()}.String()))
	assert.IsType(t, api.JoinVoice409JSONResponse{}, join(lounge.String()))
	built.settings.err = errBroken
	_, err := handler.JoinVoice(as(people[1]), api.JoinVoiceRequestObject{Body: &api.VoiceJoin{Room: lounge.String()}})
	require.ErrorIs(t, err, errBroken)
}

func TestRejoinLeaveAndStateOverHTTP(t *testing.T) {
	built := newFixture(t)
	handler := built.handler(&fakeAdminSettings{}, fakeUsers{})

	response, err := handler.RejoinVoice(as(people[1]), api.RejoinVoiceRequestObject{})
	require.NoError(t, err)
	assert.IsType(t, api.RejoinVoice409JSONResponse{}, response)
	state, err := handler.SetVoiceState(as(people[1]), api.SetVoiceStateRequestObject{Body: &api.VoiceSelfState{Mute: true}})
	require.NoError(t, err)
	assert.IsType(t, api.SetVoiceState409JSONResponse{}, state)

	built.joinAll(t, lounge, 1, 2)
	response, err = handler.RejoinVoice(as(people[1]), api.RejoinVoiceRequestObject{})
	require.NoError(t, err)
	assert.IsType(t, api.RejoinVoice200JSONResponse{}, response)
	state, err = handler.SetVoiceState(as(people[1]), api.SetVoiceStateRequestObject{Body: &api.VoiceSelfState{Mute: true, Video: true}})
	require.NoError(t, err)
	room := state.(api.SetVoiceState200JSONResponse) //nolint:forcetypeassert // the test fails on a panic too
	assert.True(t, room.Participants[0].SelfMute)
	assert.True(t, room.Participants[0].Video)

	built.channels.set(lounge, people[1], func(grant *ChannelGrant) { grant.Screen = false })
	state, err = handler.SetVoiceState(as(people[1]), api.SetVoiceStateRequestObject{Body: &api.VoiceSelfState{Screen: true}})
	require.NoError(t, err)
	assert.IsType(t, api.SetVoiceState403JSONResponse{}, state)
	built.settings.err = errBroken
	_, err = handler.SetVoiceState(as(people[1]), api.SetVoiceStateRequestObject{Body: &api.VoiceSelfState{}})
	require.ErrorIs(t, err, errBroken)
	built.channels.set(lounge, people[1], func(grant *ChannelGrant) { grant.Connect = false })
	response, err = handler.RejoinVoice(as(people[1]), api.RejoinVoiceRequestObject{})
	require.NoError(t, err)
	assert.IsType(t, api.RejoinVoice409JSONResponse{}, response, "losing access ends the call")

	left, err := handler.LeaveVoice(as(people[1]), api.LeaveVoiceRequestObject{})
	require.NoError(t, err)
	assert.IsType(t, api.LeaveVoice204Response{}, left)
}

func TestRoomsOverHTTP(t *testing.T) {
	built := newFixture(t)
	handler := built.handler(&fakeAdminSettings{}, fakeUsers{})
	built.joinAll(t, lounge, 1, 3)

	room, err := handler.GetVoiceRoom(as(people[4]), api.GetVoiceRoomRequestObject{Room: lounge.String()})
	require.NoError(t, err)
	assert.Len(t, room.(api.GetVoiceRoom200JSONResponse).Participants, 2) //nolint:forcetypeassert // the test fails on a panic too
	empty, err := handler.GetVoiceRoom(as(people[4]), api.GetVoiceRoomRequestObject{Room: stage.String()})
	require.NoError(t, err)
	emptyRoom := empty.(api.GetVoiceRoom200JSONResponse) //nolint:forcetypeassert // the test fails on a panic too
	assert.Empty(t, emptyRoom.Participants)
	assert.Nil(t, emptyRoom.Transport)
	for request, want := range map[string]any{"nope": api.GetVoiceRoom400JSONResponse{}, conversation.String(): api.GetVoiceRoom404JSONResponse{}} {
		response, err := handler.GetVoiceRoom(as(people[5]), api.GetVoiceRoomRequestObject{Room: request})
		require.NoError(t, err)
		assert.IsType(t, want, response)
	}

	list, err := handler.ListServerVoiceRooms(as(people[4]), api.ListServerVoiceRoomsRequestObject{ServerId: testServer})
	require.NoError(t, err)
	assert.Len(t, list.(api.ListServerVoiceRooms200JSONResponse).Rooms, 1) //nolint:forcetypeassert // the test fails on a panic too
	outsider, err := handler.ListServerVoiceRooms(as(uuid.New()), api.ListServerVoiceRoomsRequestObject{ServerId: testServer})
	require.NoError(t, err)
	assert.IsType(t, api.ListServerVoiceRooms404JSONResponse{}, outsider)
	built.channels.members = errBroken
	_, err = handler.ListServerVoiceRooms(as(people[4]), api.ListServerVoiceRoomsRequestObject{ServerId: testServer})
	require.ErrorIs(t, err, errBroken)
}

func TestModerateOverHTTP(t *testing.T) {
	built := newFixture(t)
	handler := built.handler(&fakeAdminSettings{}, fakeUsers{})
	built.joinAll(t, lounge, 1, 3)
	yes := true
	moderate := func(moderator uuid.UUID, server uuid.UUID, target uuid.UUID, change api.VoiceModeration) api.ModerateVoiceMemberResponseObject {
		response, err := handler.ModerateVoiceMember(as(moderator), api.ModerateVoiceMemberRequestObject{ServerId: server, UserId: target, Body: &change})
		require.NoError(t, err)
		return response
	}

	muted := moderate(people[0], testServer, people[1], api.VoiceModeration{ServerMute: &yes})
	require.IsType(t, api.ModerateVoiceMember200JSONResponse{}, muted)
	assert.True(t, muted.(api.ModerateVoiceMember200JSONResponse).Participants[0].ServerMute) //nolint:forcetypeassert // checked above
	assert.IsType(t, api.ModerateVoiceMember403JSONResponse{}, moderate(people[2], testServer, people[1], api.VoiceModeration{ServerMute: &yes}))
	missing := uuid.New()
	assert.IsType(t, api.ModerateVoiceMember404JSONResponse{}, moderate(people[0], testServer, people[1], api.VoiceModeration{MoveTo: &missing}))
	assert.IsType(t, api.ModerateVoiceMember409JSONResponse{}, moderate(people[0], otherServer, people[1], api.VoiceModeration{ServerMute: &yes}))
	assert.IsType(t, api.ModerateVoiceMember409JSONResponse{}, moderate(people[0], testServer, people[6], api.VoiceModeration{ServerMute: &yes}))
	built.channels.set(lounge, people[0], func(*ChannelGrant) {})
	delete(built.channels.grants[lounge.ID], people[0])
	assert.IsType(t, api.ModerateVoiceMember404JSONResponse{}, moderate(people[0], testServer, people[1], api.VoiceModeration{ServerMute: &yes}))
}

func TestVoiceSettingsOverHTTP(t *testing.T) {
	built := newFixture(t)
	settings := &fakeAdminSettings{policy: instanceconfig.VoicePolicy{Mode: ModeAuto, P2PCap: 6}}
	handler := built.handler(settings, fakeUsers{})

	read, err := handler.GetVoiceSettings(as(people[0]), api.GetVoiceSettingsRequestObject{})
	require.NoError(t, err)
	assert.Equal(t, api.GetVoiceSettings200JSONResponse{Mode: ModeAuto, P2pCap: 6, TurnHealthy: true}, read)
	changed, err := handler.UpdateVoiceSettings(as(people[0]), api.UpdateVoiceSettingsRequestObject{Body: &api.VoicePolicy{Mode: ModeSFU, P2pCap: 4}})
	require.NoError(t, err)
	assert.IsType(t, api.UpdateVoiceSettings204Response{}, changed)
	assert.Equal(t, instanceconfig.VoicePolicy{Mode: ModeSFU, P2PCap: 4}, settings.policy)
	invalid, err := handler.UpdateVoiceSettings(as(people[0]), api.UpdateVoiceSettingsRequestObject{Body: &api.VoicePolicy{Mode: "loud", P2pCap: 4}})
	require.NoError(t, err)
	assert.IsType(t, api.UpdateVoiceSettings400JSONResponse{}, invalid)

	notAdmin, err := handler.GetVoiceSettings(as(people[1]), api.GetVoiceSettingsRequestObject{})
	require.NoError(t, err)
	assert.IsType(t, api.GetVoiceSettings403JSONResponse{}, notAdmin)
	update, err := handler.UpdateVoiceSettings(as(people[1]), api.UpdateVoiceSettingsRequestObject{Body: &api.VoicePolicy{Mode: ModeSFU, P2pCap: 4}})
	require.NoError(t, err)
	assert.IsType(t, api.UpdateVoiceSettings403JSONResponse{}, update)

	settings.err = errBroken
	_, err = handler.GetVoiceSettings(as(people[0]), api.GetVoiceSettingsRequestObject{})
	require.ErrorIs(t, err, errBroken)
	_, err = handler.UpdateVoiceSettings(as(people[0]), api.UpdateVoiceSettingsRequestObject{Body: &api.VoicePolicy{Mode: ModeSFU, P2pCap: 4}})
	require.ErrorIs(t, err, errBroken)
	broken := built.handler(settings, fakeUsers{err: errors.New("database down")})
	_, err = broken.GetVoiceSettings(as(people[0]), api.GetVoiceSettingsRequestObject{})
	require.Error(t, err)
	_, err = broken.UpdateVoiceSettings(as(people[0]), api.UpdateVoiceSettingsRequestObject{Body: &api.VoicePolicy{}})
	require.Error(t, err)
}

func TestHandlersNeedASession(t *testing.T) {
	handler := newFixture(t).handler(&fakeAdminSettings{}, fakeUsers{})
	ctx := context.Background()
	calls := []func() error{
		func() error { _, err := handler.JoinVoice(ctx, api.JoinVoiceRequestObject{}); return err },
		func() error { _, err := handler.RejoinVoice(ctx, api.RejoinVoiceRequestObject{}); return err },
		func() error { _, err := handler.LeaveVoice(ctx, api.LeaveVoiceRequestObject{}); return err },
		func() error { _, err := handler.SetVoiceState(ctx, api.SetVoiceStateRequestObject{}); return err },
		func() error { _, err := handler.GetVoiceRoom(ctx, api.GetVoiceRoomRequestObject{}); return err },
		func() error {
			_, err := handler.ListServerVoiceRooms(ctx, api.ListServerVoiceRoomsRequestObject{})
			return err
		},
		func() error {
			_, err := handler.ModerateVoiceMember(ctx, api.ModerateVoiceMemberRequestObject{})
			return err
		},
	}
	for _, call := range calls {
		require.ErrorIs(t, call(), errNoPrincipal)
	}
}
