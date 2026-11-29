package push

import (
	"context"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aazam476/nexus-chat/apps/server/internal/delivery"
)

func TestSettingsSilencePushes(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	alice := f.device(t, "alice")
	names := []string{"dnd", "nothing", "muted", "mute_over", "mentions", "plain"}
	devices := map[string]Device{}
	for _, name := range names {
		devices[name] = f.relayDevice(t, name, "h_"+name)
	}
	conversation := f.conversation(alice, devices["dnd"], devices["nothing"], devices["muted"], devices["mute_over"], devices["mentions"], devices["plain"])
	later, earlier := now.Add(time.Hour), now.Add(-time.Hour)
	require.NoError(t, f.service.SetPreferences(ctx, devices["dnd"].UserID, Preferences{DND: true}))
	require.NoError(t, f.service.SetScope(ctx, devices["nothing"].UserID, Scope{Kind: ScopeConversation, ID: conversation, Level: LevelNothing}))
	require.NoError(t, f.service.SetScope(ctx, devices["muted"].UserID, Scope{Kind: ScopeConversation, ID: conversation, Level: LevelAll, MutedUntil: &later}))
	require.NoError(t, f.service.SetScope(ctx, devices["mute_over"].UserID, Scope{Kind: ScopeConversation, ID: conversation, Level: LevelAll, MutedUntil: &earlier}))
	require.NoError(t, f.service.SetScope(ctx, devices["mentions"].UserID, Scope{Kind: ScopeConversation, ID: conversation, Level: LevelMentions}))

	f.service.deliver(ctx, message(conversation, alice))

	assert.ElementsMatch(t, []string{"h_mute_over", "h_mentions", "h_plain"}, handlesIn(f.relay.batches),
		"mentions-only is left to the device, which can read the message")
}

func TestTheMostSpecificSettingWins(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	alice := f.device(t, "alice")
	serverID, channelID, threadID := uuid.New(), uuid.New(), uuid.New()
	f.exec(t, "INSERT INTO servers (id, name, owner_id, created_at) VALUES ($1, 'Gaming', $2, $3)", serverID, alice.UserID, now)
	f.exec(t, `INSERT INTO server_channels (id, server_id, kind, name, position, created_at)
		VALUES ($1, $2, 'text', 'general', 0, $3)`, channelID, serverID, now)
	quietServer := f.relayDevice(t, "quiet_server", "h_quiet_server")
	loudChannel := f.relayDevice(t, "loud_channel", "h_loud_channel")
	quietThread := f.relayDevice(t, "quiet_thread", "h_quiet_thread")
	for _, device := range []Device{quietServer, loudChannel, quietThread} {
		require.NoError(t, f.service.SetScope(ctx, device.UserID, Scope{Kind: ScopeServer, ID: serverID, Level: LevelNothing}))
	}
	require.NoError(t, f.service.SetScope(ctx, loudChannel.UserID, Scope{Kind: ScopeChannel, ID: channelID, Level: LevelAll}))
	require.NoError(t, f.service.SetScope(ctx, quietThread.UserID, Scope{Kind: ScopeChannel, ID: channelID, Level: LevelAll}))
	require.NoError(t, f.service.SetScope(ctx, quietThread.UserID, Scope{Kind: ScopeThread, ID: threadID, Level: LevelNothing}))
	audience := f.conversation(alice, quietServer, loudChannel, quietThread)
	inChannel := delivery.SentMessage{ConversationID: audience, SenderID: alice.UserID, ChannelID: &channelID}
	inThread := inChannel
	inThread.ThreadRootID = &threadID

	f.service.deliver(ctx, inChannel)
	assert.ElementsMatch(t, []string{"h_loud_channel", "h_quiet_thread"}, handlesIn(f.relay.batches))
	f.relay.batches = nil
	f.service.deliver(ctx, inThread)
	assert.Equal(t, []string{"h_loud_channel"}, handlesIn(f.relay.batches))

	f.relay.batches = nil
	f.service.deliver(ctx, delivery.SentMessage{ConversationID: audience, SenderID: alice.UserID, ChannelID: ptr(uuid.New())})
	assert.Empty(t, f.relay.batches, "a channel that does not exist sends nothing")
}

func ptr(id uuid.UUID) *uuid.UUID { return &id }

func TestPreferencesAndScopesAreKept(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	me := f.device(t, "myself")

	preferences, err := f.service.Preferences(ctx, me.UserID)
	require.NoError(t, err)
	assert.Equal(t, Preferences{ShowPreview: true}, preferences, "previews on, do not disturb off")
	require.NoError(t, f.service.SetPreferences(ctx, me.UserID, Preferences{DND: true, ShowPreview: false}))
	preferences, err = f.service.Preferences(ctx, me.UserID)
	require.NoError(t, err)
	assert.Equal(t, Preferences{DND: true}, preferences)

	id := uuid.New()
	until := now.Add(8 * time.Hour)
	require.NoError(t, f.service.SetScope(ctx, me.UserID, Scope{Kind: ScopeServer, ID: id, Level: LevelMentions}))
	require.NoError(t, f.service.SetScope(ctx, me.UserID, Scope{Kind: ScopeServer, ID: id, Level: LevelAll, MutedUntil: &until}))
	scopes, err := f.service.Scopes(ctx, me.UserID)
	require.NoError(t, err)
	require.Len(t, scopes, 1)
	assert.Equal(t, LevelAll, scopes[0].Level)
	assert.True(t, until.Equal(*scopes[0].MutedUntil))

	require.ErrorIs(t, f.service.SetScope(ctx, me.UserID, Scope{Kind: "planet", ID: id, Level: LevelAll}), ErrInvalidScope)
	require.ErrorIs(t, f.service.SetScope(ctx, me.UserID, Scope{Kind: ScopeServer, ID: id, Level: "loud"}), ErrInvalidScope)
	require.ErrorIs(t, f.service.ResetScope(ctx, me.UserID, "planet", id), ErrInvalidScope)
	require.NoError(t, f.service.ResetScope(ctx, me.UserID, ScopeServer, id))
	scopes, err = f.service.Scopes(ctx, me.UserID)
	require.NoError(t, err)
	assert.Empty(t, scopes)

	f.pool.Close()
	_, err = f.service.Preferences(ctx, me.UserID)
	require.Error(t, err)
	_, err = f.service.Scopes(ctx, me.UserID)
	require.Error(t, err)
}
