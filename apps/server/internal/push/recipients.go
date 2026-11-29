package push

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"

	"github.com/aazam476/nexus-chat/apps/server/internal/delivery"
	"github.com/aazam476/nexus-chat/apps/server/internal/push/store"
)

// recipients returns the members who should get a push for sent: not the
// sender, not anyone with an app open, and not anyone whose settings say
// nothing for this message.
func (service *Service) recipients(ctx context.Context, sent delivery.SentMessage) ([]uuid.UUID, error) {
	members, err := service.dependencies.Members.MemberIDs(ctx, sent.ConversationID)
	if err != nil {
		return nil, fmt.Errorf("listing members: %w", err)
	}
	away := make([]uuid.UUID, 0, len(members))
	for _, member := range members {
		if member != sent.SenderID && !service.dependencies.Presence.Active(member) && !slices.Contains(away, member) {
			away = append(away, member)
		}
	}
	if len(away) == 0 {
		return nil, nil
	}
	return service.audible(ctx, away, sent)
}

// audible drops users on do not disturb and users whose most specific
// setting for this message is "nothing" or a mute still running. The order,
// most specific first: thread, channel, conversation (DM or group), server.
// "mentions" counts as audible here; the device decides after decrypting.
func (service *Service) audible(ctx context.Context, users []uuid.UUID, sent delivery.SentMessage) ([]uuid.UUID, error) {
	order, err := service.scopeOrder(ctx, sent)
	if err != nil {
		return nil, err
	}
	quiet, err := service.queries.DoNotDisturb(ctx, users)
	if err != nil {
		return nil, fmt.Errorf("reading do not disturb: %w", err)
	}
	scopeIDs := make([]uuid.UUID, len(order))
	for index, scope := range order {
		scopeIDs[index] = scope.id
	}
	settings, err := service.queries.ScopesFor(ctx, store.ScopesForParams{UserIds: users, ScopeIds: scopeIDs})
	if err != nil {
		return nil, fmt.Errorf("reading notification settings: %w", err)
	}
	now := service.dependencies.Clock.Now()
	audible := make([]uuid.UUID, 0, len(users))
	for _, user := range users {
		if !slices.Contains(quiet, user) && !silenced(user, order, settings, now) {
			audible = append(audible, user)
		}
	}
	return audible, nil
}

type scopeRef struct {
	kind string
	id   uuid.UUID
}

// scopeOrder lists the scopes a message belongs to, most specific first.
func (service *Service) scopeOrder(ctx context.Context, sent delivery.SentMessage) ([]scopeRef, error) {
	var order []scopeRef
	if sent.ThreadRootID != nil {
		order = append(order, scopeRef{ScopeThread, *sent.ThreadRootID})
	}
	if sent.ChannelID != nil {
		order = append(order, scopeRef{ScopeChannel, *sent.ChannelID})
	}
	order = append(order, scopeRef{ScopeConversation, sent.ConversationID})
	if sent.ChannelID != nil {
		serverID, err := service.queries.ChannelServer(ctx, *sent.ChannelID)
		if err != nil {
			return nil, fmt.Errorf("finding the channel's server: %w", err)
		}
		order = append(order, scopeRef{ScopeServer, serverID})
	}
	return order, nil
}

// silenced applies the user's most specific setting among order.
func silenced(user uuid.UUID, order []scopeRef, settings []store.NotificationScope, now time.Time) bool {
	for _, scope := range order {
		for _, setting := range settings {
			if setting.UserID != user || setting.ScopeKind != scope.kind || setting.ScopeID != scope.id {
				continue
			}
			muted := setting.MutedUntil != nil && setting.MutedUntil.After(now)
			return muted || setting.Level == LevelNothing
		}
	}
	return false
}
