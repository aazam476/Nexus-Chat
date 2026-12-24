package push

import (
	"context"
	"crypto/ed25519"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/aazam476/nexus-chat/apps/server/internal/delivery"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/clock"
	"github.com/aazam476/nexus-chat/apps/server/internal/push/store"
)

// queueSize is how many sent messages may wait for the push worker. When
// it is full, pushes are dropped (and logged) rather than slowing sending;
// the devices still get every message when they next connect.
const queueSize = 1024

// Settings is the part of instanceconfig.Service push needs.
type Settings interface {
	PushMode(ctx context.Context) (string, error)
	SetPushMode(ctx context.Context, mode string) error
	Domain(ctx context.Context) (string, error)
}

// Members lists who is in a conversation; delivery's membership does.
type Members interface {
	MemberIDs(ctx context.Context, conversationID uuid.UUID) ([]uuid.UUID, error)
}

// Presence says whether a user has an app open right now; such users get
// the message over the WebSocket and need no push. The realtime hub does.
type Presence interface {
	Active(userID uuid.UUID) bool
}

// relayAPI is the push relay as the service uses it; [RelayClient] is it.
type relayAPI interface {
	Register(ctx context.Context, domain string, now time.Time) error
	Send(ctx context.Context, pushes []relayPush) ([]relayResult, error)
	DeleteHandle(ctx context.Context, handle string) error
}

// webPusher sends Web Push messages; [WebPushSender] is it.
type webPusher interface {
	Send(ctx context.Context, message webPushMessage) error
	PublicKey() string
}

// Dependencies are what [NewService] needs.
type Dependencies struct {
	Pool     *pgxpool.Pool
	Settings Settings
	Members  Members
	Presence Presence
	// Relay is nil when no PUSH_RELAY_URL is configured.
	Relay    relayAPI
	RelayURL string
	WebPush  webPusher
	// PushKey is the public half of the key Relay signs with.
	PushKey ed25519.PublicKey
	// FederationKey is the public half of the instance's federation key,
	// published in discovery for other instances; unset, discovery has no
	// federation fields.
	FederationKey ed25519.PublicKey
	// AdminEmail identifies the instance to Web Push services when it has
	// no domain yet (RFC 8292 §2.1).
	AdminEmail string
	Clock      clock.Clock
	Logger     *slog.Logger
}

// Service sends pushes and keeps devices' registrations and users'
// notification settings.
type Service struct {
	dependencies Dependencies
	queries      *store.Queries
	queue        chan delivery.SentMessage
	relayState   *relayState
}

// NewService returns a Service. Call [Service.Run] to start sending.
func NewService(dependencies Dependencies) *Service {
	return &Service{
		dependencies: dependencies,
		queries:      store.New(dependencies.Pool),
		queue:        make(chan delivery.SentMessage, queueSize),
		relayState:   &relayState{},
	}
}

// MessageSent queues pushes for a stored message. It never blocks the
// sender; it implements delivery.Pusher.
func (service *Service) MessageSent(ctx context.Context, sent delivery.SentMessage) {
	select {
	case service.queue <- sent:
	default:
		service.dependencies.Logger.WarnContext(ctx, "push queue full; dropping a message's pushes")
	}
}
