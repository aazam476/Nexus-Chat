package push

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/aazam476/nexus-chat/apps/server/internal/push/store"
)

// Scope kinds a notification setting applies to.
const (
	ScopeConversation = "conversation"
	ScopeServer       = "server"
	ScopeChannel      = "channel"
	ScopeThread       = "thread"
)

// Notification levels.
const (
	LevelAll      = "all"
	LevelMentions = "mentions"
	LevelNothing  = "nothing"
)

// ErrInvalidScope means an unknown scope kind or level.
var ErrInvalidScope = errors.New(`a setting is for a conversation, server, channel or thread, at level "all", "mentions" or "nothing"`)

// Preferences are a user's notification preferences.
type Preferences struct {
	DND         bool
	ShowPreview bool
}

// Scope is a user's setting for one conversation, server, channel or thread.
type Scope struct {
	Kind       string
	ID         uuid.UUID
	Level      string
	MutedUntil *time.Time
}

// Preferences returns a user's preferences; previews on and do not disturb
// off until they change them.
func (service *Service) Preferences(ctx context.Context, userID uuid.UUID) (Preferences, error) {
	row, err := service.queries.Preferences(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Preferences{ShowPreview: true}, nil
	}
	if err != nil {
		return Preferences{}, fmt.Errorf("reading notification preferences: %w", err)
	}
	return Preferences{DND: row.Dnd, ShowPreview: row.ShowPreview}, nil
}

// SetPreferences saves a user's preferences.
func (service *Service) SetPreferences(ctx context.Context, userID uuid.UUID, preferences Preferences) error {
	err := service.queries.SavePreferences(ctx, store.SavePreferencesParams{
		UserID: userID, Dnd: preferences.DND, ShowPreview: preferences.ShowPreview,
	})
	return wrap("saving notification preferences", err)
}

// Scopes lists the settings a user changed.
func (service *Service) Scopes(ctx context.Context, userID uuid.UUID) ([]Scope, error) {
	rows, err := service.queries.Scopes(ctx, userID)
	if err != nil {
		return nil, fmt.Errorf("reading notification settings: %w", err)
	}
	scopes := make([]Scope, len(rows))
	for index, row := range rows {
		scopes[index] = Scope{Kind: row.ScopeKind, ID: row.ScopeID, Level: row.Level, MutedUntil: row.MutedUntil}
	}
	return scopes, nil
}

// SetScope saves a user's setting for one scope.
func (service *Service) SetScope(ctx context.Context, userID uuid.UUID, scope Scope) error {
	if !validKind(scope.Kind) || !slices.Contains([]string{LevelAll, LevelMentions, LevelNothing}, scope.Level) {
		return ErrInvalidScope
	}
	err := service.queries.SaveScope(ctx, store.SaveScopeParams{
		UserID: userID, ScopeKind: scope.Kind, ScopeID: scope.ID, Level: scope.Level, MutedUntil: scope.MutedUntil,
	})
	return wrap("saving a notification setting", err)
}

// ResetScope removes a user's setting for one scope.
func (service *Service) ResetScope(ctx context.Context, userID uuid.UUID, kind string, scopeID uuid.UUID) error {
	if !validKind(kind) {
		return ErrInvalidScope
	}
	err := service.queries.DeleteScope(ctx, store.DeleteScopeParams{UserID: userID, ScopeKind: kind, ScopeID: scopeID})
	return wrap("resetting a notification setting", err)
}

func validKind(kind string) bool {
	return slices.Contains([]string{ScopeConversation, ScopeServer, ScopeChannel, ScopeThread}, kind)
}
