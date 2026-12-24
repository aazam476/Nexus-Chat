package remoteusers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	accountsstore "github.com/aazam476/nexus-chat/apps/server/internal/accounts/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/federation"
	"github.com/aazam476/nexus-chat/apps/server/internal/platform/clock"
)

// refreshAfter is how old a remote profile may be before it is fetched again.
const refreshAfter = 24 * time.Hour

// maximumResponse is the largest answer read from a home instance.
const maximumResponse = 1 << 20

// Why a remote user could not be found.
var (
	// ErrNotFound: the home instance has no such user.
	ErrNotFound = errors.New("remoteusers: the user does not exist on their instance")
	// ErrHomeFailed: the home instance could not be reached or answered with an error.
	ErrHomeFailed = errors.New("remoteusers: the user's instance did not answer")
)

// Home is where a remote account's user lives.
type Home struct {
	Domain string
	// Name is the username on Domain.
	Name string
}

// Store is the part of the accounts store remote accounts need.
type Store interface {
	GetRemoteUser(ctx context.Context, arg accountsstore.GetRemoteUserParams) (accountsstore.User, error)
	UpsertRemoteUser(ctx context.Context, arg accountsstore.UpsertRemoteUserParams) (accountsstore.User, error)
	GetUserByID(ctx context.Context, id uuid.UUID) (accountsstore.User, error)
}

// Sender sends signed requests to other instances; *federation.Client is one.
type Sender interface {
	Do(ctx context.Context, domain string, request federation.Request) (*http.Response, error)
}

// Service finds, creates and refreshes remote accounts.
type Service struct {
	store  Store
	sender Sender
	clock  clock.Clock
}

// NewService returns a Service.
func NewService(store Store, sender Sender, now clock.Clock) *Service {
	return &Service{store: store, sender: sender, clock: now}
}

// Profile is a user's public profile as their home instance publishes it.
type Profile struct {
	Username    string `json:"username"`
	DisplayName string `json:"display_name"`
	Bio         string `json:"bio"`
}

// Resolve returns the local account of name@domain, creating it or
// refreshing its profile from the home instance when it is missing or old.
func (service *Service) Resolve(ctx context.Context, domain, name string) (uuid.UUID, error) {
	user, err := service.store.GetRemoteUser(ctx, accountsstore.GetRemoteUserParams{Username: name, HomeDomain: domain})
	switch {
	case err == nil && user.RemoteFetchedAt != nil && service.clock.Now().Sub(*user.RemoteFetchedAt) < refreshAfter:
		return user.ID, nil
	case err != nil && !errors.Is(err, pgx.ErrNoRows):
		return uuid.Nil, err
	}
	var profile Profile
	if fetchErr := service.get(ctx, Home{Domain: domain, Name: name}, "", &profile); fetchErr != nil {
		if err == nil && !errors.Is(fetchErr, ErrNotFound) {
			return user.ID, nil // keep the old profile while the home instance is down
		}
		return uuid.Nil, fetchErr
	}
	id := uuid.Must(uuid.NewV7())
	user, err = service.store.UpsertRemoteUser(ctx, accountsstore.UpsertRemoteUserParams{
		// The address can never be delivered (RFC 6761), so no email reaches a remote account.
		ID: id, Email: id.String() + "@remote.invalid", Username: name, HomeDomain: domain,
		DisplayName: trimmed(profile.DisplayName, name, 32), Bio: trimmed(profile.Bio, "", 500), Now: service.clock.Now(),
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("remoteusers: saving %s@%s: %w", name, domain, err)
	}
	return user.ID, nil
}

// HomeOf returns where userID lives, or false for this instance's own users.
func (service *Service) HomeOf(ctx context.Context, userID uuid.UUID) (Home, bool, error) {
	user, err := service.store.GetUserByID(ctx, userID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Home{}, false, nil
	}
	if err != nil || user.HomeDomain == nil {
		return Home{}, false, err
	}
	name := user.Username[:len(user.Username)-len(*user.HomeDomain)-1]
	return Home{Domain: *user.HomeDomain, Name: name}, true, nil
}

// get fetches GET /users/{name}{suffix} from the user's home into out.
func (service *Service) get(ctx context.Context, home Home, suffix string, out any) error {
	return service.call(ctx, home, federation.Request{Method: http.MethodGet, Path: "/users/" + url.PathEscape(home.Name) + suffix}, out)
}

// call sends request to the user's home and decodes the JSON answer into out.
func (service *Service) call(ctx context.Context, home Home, request federation.Request, out any) error {
	response, err := service.sender.Do(ctx, home.Domain, request)
	if err != nil {
		return errors.Join(ErrHomeFailed, err)
	}
	defer func() { _ = response.Body.Close() }()
	switch {
	case response.StatusCode == http.StatusNotFound:
		return ErrNotFound
	case response.StatusCode != http.StatusOK:
		return fmt.Errorf("%w: %s answered %d", ErrHomeFailed, home.Domain, response.StatusCode)
	}
	if err := json.NewDecoder(io.LimitReader(response.Body, maximumResponse)).Decode(out); err != nil {
		return errors.Join(ErrHomeFailed, err)
	}
	return nil
}

// trimmed is text cut to limit characters, as local profiles are, or fallback when empty.
func trimmed(text, fallback string, limit int) string {
	runes := []rune(text)
	if len(runes) == 0 {
		runes = []rune(fallback)
	}
	return string(runes[:min(len(runes), limit)])
}
