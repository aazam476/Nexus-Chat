package push

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"

	"github.com/aazam476/nexus-chat/apps/server/internal/delivery"
	"github.com/aazam476/nexus-chat/apps/server/internal/instanceconfig"
	"github.com/aazam476/nexus-chat/apps/server/internal/push/store"
)

// Push settings.
const (
	// messageTTLSeconds is how long the platform keeps trying to deliver: a
	// day, after which the message is old news and the app fetches it
	// anyway when opened.
	messageTTLSeconds = 24 * 60 * 60
	// relayBatchSize is the relay's batch limit (§2.3).
	relayBatchSize = 500
)

// deliver sends the pushes for one stored message.
func (service *Service) deliver(ctx context.Context, sent delivery.SentMessage) {
	mode, err := service.dependencies.Settings.PushMode(ctx)
	if err != nil || mode == instanceconfig.PushOff {
		service.logIf(ctx, "reading the push mode", err)
		return
	}
	users, err := service.recipients(ctx, sent)
	if err != nil || len(users) == 0 {
		service.logIf(ctx, "choosing push recipients", err)
		return
	}
	registrations, err := service.queries.RegistrationsOf(ctx, users)
	if err != nil {
		service.logIf(ctx, "reading push registrations", err)
		return
	}
	relayDomain, err := service.relayDomain(ctx)
	service.logIf(ctx, "checking the push relay settings", err)
	service.sendAll(ctx, relayDomain != "", registrations, messageEnvelope(sent.ConversationID, sent.MessageID, sent.Archive))
}

// sendAll sends payload to every registration: Web Push ones one by one,
// relay ones in batches when the relay is in use.
func (service *Service) sendAll(ctx context.Context, useRelay bool, registrations []store.PushRegistration, payload []byte) {
	var handles []string
	for _, registration := range registrations {
		if registration.Kind == kindRelay {
			handles = append(handles, *registration.Handle)
		} else {
			service.sendWebPush(ctx, registration, payload)
		}
	}
	if useRelay && len(handles) > 0 {
		service.sendRelay(ctx, handles, payload)
	}
}

// sendRelay sends payload to every handle, in batches.
func (service *Service) sendRelay(ctx context.Context, handles []string, payload []byte) {
	encoded := base64.RawURLEncoding.EncodeToString(payload)
	for start := 0; start < len(handles); start += relayBatchSize {
		batch := handles[start:min(start+relayBatchSize, len(handles))]
		pushes := make([]relayPush, len(batch))
		for index, handle := range batch {
			pushes[index] = relayPush{Handle: handle, Priority: "high", TTLSeconds: messageTTLSeconds, Payload: encoded}
		}
		results, err := service.dependencies.Relay.Send(ctx, pushes)
		if err != nil {
			service.logIf(ctx, "sending pushes to the relay", err)
			return
		}
		for index, result := range results {
			service.relayAnswered(ctx, batch[index], result)
		}
	}
}

// relayAnswered acts on the relay's answer for one handle.
func (service *Service) relayAnswered(ctx context.Context, handle string, result relayResult) {
	switch result.Error {
	case "handle_unknown", "handle_wrong_instance":
		// The device must register again; until then its handle is useless.
		service.logIf(ctx, "dropping an unknown handle", service.forgetHandle(ctx, handle))
	case "instance_blocked":
		service.relayState.set(RelayBlocked, result.Reason, service.dependencies.Clock.Now())
	case "":
	default:
		service.dependencies.Logger.DebugContext(ctx, "push not delivered", slog.String("error", result.Error))
	}
}

// forgetHandle deletes the registrations using a handle the relay no longer
// knows, and drops the deletion that queues, since there is nothing left to
// delete at the relay.
func (service *Service) forgetHandle(ctx context.Context, handle string) error {
	if err := service.queries.DeleteRegistrationsWithHandle(ctx, &handle); err != nil {
		return fmt.Errorf("deleting registrations: %w", err)
	}
	return wrap("dropping the queued deletion", service.queries.DeleteQueuedHandle(ctx, handle))
}

// sendWebPush sends payload to one Web Push subscription.
func (service *Service) sendWebPush(ctx context.Context, registration store.PushRegistration, payload []byte) {
	subject, err := service.subject(ctx)
	if err != nil {
		service.logIf(ctx, "reading the domain", err)
		return
	}
	err = service.dependencies.WebPush.Send(ctx, webPushMessage{
		subscription: subscription{Endpoint: *registration.Endpoint, P256dh: registration.P256dh, Auth: registration.Auth},
		payload:      payload, high: true, ttlSeconds: messageTTLSeconds, subject: subject,
	})
	if errors.Is(err, errSubscriptionGone) {
		err = service.queries.DeleteRegistrationsWithEndpoint(ctx, registration.Endpoint)
	}
	service.logIf(ctx, "sending Web Push", err)
}

// subject identifies the instance to Web Push services: its site, or its
// admin's address before it has a domain.
func (service *Service) subject(ctx context.Context) (string, error) {
	domain, err := service.dependencies.Settings.Domain(ctx)
	if err != nil {
		return "", err
	}
	if domain != "" {
		return "https://" + domain, nil
	}
	return "mailto:" + service.dependencies.AdminEmail, nil
}

// sendDeletions deletes queued handles at the relay (§2.6). Without a
// relay there is nobody to tell, so the queue is simply emptied.
func (service *Service) sendDeletions(ctx context.Context) {
	handles, err := service.queries.QueuedHandleDeletions(ctx, relayBatchSize)
	if err != nil {
		service.logIf(ctx, "reading queued handle deletions", err)
		return
	}
	for _, handle := range handles {
		if service.dependencies.Relay != nil {
			if err := service.dependencies.Relay.DeleteHandle(ctx, handle); err != nil {
				service.logIf(ctx, "deleting a handle at the relay", err)
				continue
			}
		}
		service.logIf(ctx, "dropping a sent handle deletion", service.queries.DeleteQueuedHandle(ctx, handle))
	}
}

// wrap adds context to err, keeping nil as nil.
func wrap(action string, err error) error {
	if err == nil {
		return nil
	}
	return fmt.Errorf("%s: %w", action, err)
}
