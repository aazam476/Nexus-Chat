package servers

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/aazam476/nexus-chat/apps/server/internal/permissions"
	"github.com/aazam476/nexus-chat/apps/server/internal/voice"
)

// VoiceChannel says what userID may do in a voice channel (it implements
// voice.ChannelAccess). A channel the user cannot see, or one that is not
// a voice channel, is voice.ErrNotFound.
func (service *Service) VoiceChannel(ctx context.Context, channelID uuid.UUID, userID uuid.UUID) (voice.ChannelGrant, error) {
	channel, err := service.store.GetChannel(ctx, channelID)
	if errors.Is(err, pgx.ErrNoRows) {
		return voice.ChannelGrant{}, voice.ErrNotFound
	}
	if err != nil {
		return voice.ChannelGrant{}, err
	}
	a, err := service.load(ctx, Scope{ServerID: channel.ServerID, UserID: userID})
	if errors.Is(err, ErrNotFound) {
		return voice.ChannelGrant{}, voice.ErrNotFound
	}
	if err != nil {
		return voice.ChannelGrant{}, err
	}
	mine := a.inChannel(channel.ID)
	if channel.Kind != KindVoice || !mine.Has(permissions.ViewChannel) {
		return voice.ChannelGrant{}, voice.ErrNotFound
	}
	return voice.ChannelGrant{
		ServerID: channel.ServerID, Connect: mine.Has(permissions.ConnectVoice), Speak: mine.Has(permissions.Speak),
		Video: mine.Has(permissions.Video), Screen: mine.Has(permissions.ScreenShare),
		Mute: mine.Has(permissions.MuteMembers), Deafen: mine.Has(permissions.DeafenMembers), Move: mine.Has(permissions.MoveMembers),
	}, nil
}

// ServerMemberIDs lists a server's members, who all see its voice channels'
// occupants (it implements voice.ChannelAccess).
func (service *Service) ServerMemberIDs(ctx context.Context, serverID uuid.UUID) ([]uuid.UUID, error) {
	return service.store.ServerMemberIDs(ctx, serverID)
}
