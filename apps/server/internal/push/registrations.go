package push

import (
	"context"
	"errors"
	"net/url"
	"strings"

	"github.com/google/uuid"

	"github.com/aazam476/nexus-chat/apps/server/internal/instanceconfig"
	"github.com/aazam476/nexus-chat/apps/server/internal/push/store"
)

// Kinds of registration.
const (
	kindRelay   = "relay"
	kindWebPush = "webpush"
)

// Limits on what a device registers.
const (
	maximumHandleLength   = 64
	maximumEndpointLength = 2048
	// p256dhLength is an uncompressed P-256 point (RFC 8291 §3.1).
	p256dhLength = 65
	// authLength is the authentication secret (RFC 8291 §3.2).
	authLength = 16
)

// Errors returned when registering a device.
var (
	ErrInvalidRegistration = errors.New("a registration is a relay handle, or a Web Push subscription with an https endpoint, a 65-byte p256dh key and a 16-byte auth secret")
	ErrUnavailable         = errors.New("the instance's admin turned this way of receiving notifications off")
)

// Registration is where a device receives pushes.
type Registration struct {
	Kind     string
	Handle   string
	Endpoint string
	P256dh   []byte
	Auth     []byte
}

// Device identifies a device: the user and their session.
type Device struct {
	UserID    uuid.UUID
	SessionID uuid.UUID
}

// Config is what a device needs to set up notifications.
type Config struct {
	Mode string
	// RelayURL is empty when the relay cannot be used.
	RelayURL string
	PushKey  string
	VAPIDKey string
}

// Config returns how devices can receive notifications.
func (service *Service) Config(ctx context.Context) (Config, error) {
	mode, err := service.dependencies.Settings.PushMode(ctx)
	if err != nil {
		return Config{}, err
	}
	domain, err := service.relayDomain(ctx)
	if err != nil {
		return Config{}, err
	}
	config := Config{Mode: mode, PushKey: KeyID(service.dependencies.PushKey), VAPIDKey: service.dependencies.WebPush.PublicKey()}
	if domain != "" {
		config.RelayURL = service.dependencies.RelayURL
	}
	return config, nil
}

// Register saves where device receives pushes, replacing what it had.
func (service *Service) Register(ctx context.Context, device Device, registration Registration) error {
	if err := checkRegistration(registration); err != nil {
		return err
	}
	if err := service.available(ctx, registration.Kind); err != nil {
		return err
	}
	params := store.SaveRegistrationParams{
		SessionID: device.SessionID, UserID: device.UserID, Kind: registration.Kind,
		CreatedAt: service.dependencies.Clock.Now(),
	}
	if registration.Kind == kindRelay {
		params.Handle = &registration.Handle
	} else {
		params.Endpoint, params.P256dh, params.Auth = &registration.Endpoint, registration.P256dh, registration.Auth
	}
	return wrap("saving push registration", service.queries.SaveRegistration(ctx, params))
}

// available refuses a kind the push mode does not allow.
func (service *Service) available(ctx context.Context, kind string) error {
	mode, err := service.dependencies.Settings.PushMode(ctx)
	if err != nil {
		return err
	}
	if mode == instanceconfig.PushOff {
		return ErrUnavailable
	}
	if kind == kindRelay {
		domain, err := service.relayDomain(ctx)
		if err != nil {
			return err
		}
		if domain == "" {
			return ErrUnavailable
		}
	}
	return nil
}

func checkRegistration(registration Registration) error {
	valid := false
	switch registration.Kind {
	case kindRelay:
		valid = strings.HasPrefix(registration.Handle, "h_") && len(registration.Handle) <= maximumHandleLength
	case kindWebPush:
		valid = validEndpoint(registration.Endpoint) && validKeys(registration.P256dh, registration.Auth)
	}
	if !valid {
		return ErrInvalidRegistration
	}
	return nil
}

// validEndpoint accepts an https URL without credentials.
func validEndpoint(value string) bool {
	endpoint, err := url.Parse(value)
	return err == nil && len(value) <= maximumEndpointLength && endpoint.Scheme == "https" && endpoint.Host != "" && endpoint.User == nil
}

// validKeys accepts an uncompressed P-256 point and a 16-byte secret.
func validKeys(p256dh []byte, auth []byte) bool {
	return len(p256dh) == p256dhLength && p256dh[0] == 0x04 && len(auth) == authLength
}

// Unregister stops pushes to a device. A relay handle is queued for
// deletion at the relay.
func (service *Service) Unregister(ctx context.Context, sessionID uuid.UUID) error {
	return wrap("deleting push registration", service.queries.DeleteRegistration(ctx, sessionID))
}
