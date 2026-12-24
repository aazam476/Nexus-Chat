package remoteusers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"

	"github.com/google/uuid"

	"github.com/aazam476/nexus-chat/apps/server/internal/federation"
	"github.com/aazam476/nexus-chat/apps/server/internal/social"
)

// errRemoteActor means a remote account tried to act towards another
// instance's user, which only that user's own home may relay.
var errRemoteActor = errors.New("remoteusers: a remote account cannot act towards another instance")

// Peers is social.Peers over federation: friend requests, friendships and
// blocks between this instance's users and other instances' users.
type Peers struct{ service *Service }

// Peers returns the service as social.Peers.
func (service *Service) Peers() Peers { return Peers{service: service} }

// Find returns the local account of name@domain.
func (peers Peers) Find(ctx context.Context, domain, name string) (uuid.UUID, error) {
	id, err := peers.service.Resolve(ctx, domain, name)
	switch {
	case errors.Is(err, ErrNotFound):
		return uuid.Nil, social.ErrUserNotFound
	case errors.Is(err, ErrHomeFailed):
		return uuid.Nil, errors.Join(social.ErrPeerUnreachable, err)
	}
	return id, err
}

// Tell sends POST /users/{name}/relationship to other's home, as me.
func (peers Peers) Tell(ctx context.Context, me, other uuid.UUID, action string) (social.Told, error) {
	body, err := json.Marshal(map[string]string{"action": action})
	if err != nil {
		return social.Told{}, fmt.Errorf("remoteusers: %w", err)
	}
	home, response, err := peers.send(ctx, outgoing{me: me, other: other, suffix: "/relationship", body: body})
	if err != nil || response == nil {
		return social.Told{}, err
	}
	defer func() { _ = response.Body.Close() }()
	return toldBy(home.Domain, response)
}

// MayMessage sends POST /users/{name}/direct-messages to other's home, as
// me: whether me may start a DM with them there.
func (peers Peers) MayMessage(ctx context.Context, me, other uuid.UUID) (bool, error) {
	home, response, err := peers.send(ctx, outgoing{me: me, other: other, suffix: "/direct-messages", body: []byte("{}")})
	if err != nil || response == nil {
		return false, err
	}
	defer func() { _ = response.Body.Close() }()
	if response.StatusCode == http.StatusNoContent {
		return true, nil
	}
	var answer struct {
		Code string `json:"code"`
	}
	_ = json.NewDecoder(io.LimitReader(response.Body, maximumResponse)).Decode(&answer) //nolint:errcheck // an unreadable answer is not a refusal
	switch answer.Code {
	case "not_allowed", "federation_denied", "user_not_found":
		if response.StatusCode < http.StatusInternalServerError {
			return true, social.ErrNotAllowed
		}
	}
	return true, fmt.Errorf("%w: %s answered %d", social.ErrPeerUnreachable, home.Domain, response.StatusCode)
}

// outgoing is a request one user makes towards another's home.
type outgoing struct {
	me, other uuid.UUID
	// suffix follows /users/{name}.
	suffix string
	body   []byte
}

// send sends POST /users/{name}{suffix} to other's home, as me. The
// response is nil, with no error, when other is this instance's own user.
func (peers Peers) send(ctx context.Context, request outgoing) (Home, *http.Response, error) {
	me, other, suffix, body := request.me, request.other, request.suffix, request.body
	home, remote, err := peers.service.HomeOf(ctx, other)
	if err != nil || !remote {
		return Home{}, nil, err
	}
	actor, err := peers.service.store.GetUserByID(ctx, me)
	if err != nil {
		return Home{}, nil, fmt.Errorf("remoteusers: %w", err)
	}
	if actor.HomeDomain != nil {
		return Home{}, nil, errRemoteActor
	}
	response, err := peers.service.sender.Do(ctx, home.Domain, federation.Request{
		Method: http.MethodPost, Path: "/users/" + url.PathEscape(home.Name) + suffix, Actor: actor.Username, Body: body,
	})
	if err != nil {
		return Home{}, nil, errors.Join(social.ErrPeerUnreachable, err)
	}
	return home, response, nil
}

// toldBy reads the answer to a relationship request.
func toldBy(domain string, response *http.Response) (social.Told, error) {
	var answer struct {
		Relationship string `json:"relationship"`
		Code         string `json:"code"`
	}
	decodeErr := json.NewDecoder(io.LimitReader(response.Body, maximumResponse)).Decode(&answer)
	if response.StatusCode == http.StatusOK && decodeErr == nil {
		return social.Told{Remote: true, Relationship: answer.Relationship}, nil
	}
	if refusal, known := refusals[answer.Code]; known && response.StatusCode < http.StatusInternalServerError {
		return social.Told{}, refusal
	}
	return social.Told{}, fmt.Errorf("%w: %s answered %d", social.ErrPeerUnreachable, domain, response.StatusCode)
}

// refusals are the social errors behind a peer's error codes.
var refusals = map[string]error{ //nolint:gochecknoglobals // constant lookup table
	"user_not_found":       social.ErrUserNotFound,
	"not_found":            social.ErrNotFound,
	"already_friends":      social.ErrAlreadyFriends,
	"already_requested":    social.ErrAlreadyRequested,
	"cannot_befriend_self": social.ErrSelf,
	"not_allowed":          social.ErrNotAllowed,
	"federation_denied":    social.ErrNotAllowed,
	"rate_limited":         social.ErrRateLimited,
}
