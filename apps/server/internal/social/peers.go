package social

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
)

// What a user did towards another, as told to the other user's home
// instance when they live elsewhere (ADR 0019).
const (
	ActionRequest = "request"
	ActionAccept  = "accept"
	ActionDelete  = "delete"
	ActionRemove  = "remove"
	ActionBlock   = "block"
	ActionUnblock = "unblock"
)

// ErrPeerUnreachable means the other user's instance did not answer, or
// this instance may not contact it.
var ErrPeerUnreachable = errors.New("the user's instance did not answer")

// ErrUnknownAction means an action is not one of the above.
var ErrUnknownAction = errors.New("there is no such action")

// Peers reaches other instances' users. Each instance keeps a remote
// account for the other side's user, and every change between them is
// told to the other side, which applies it under its own user's privacy
// settings: so a request their instance refuses is refused here too.
type Peers interface {
	// Find returns the local account of name@domain, made from its home's
	// profile when new.
	Find(ctx context.Context, domain, name string) (uuid.UUID, error)
	// Tell tells other's home that me did action, as me. Nothing is sent
	// when other is this instance's own user.
	Tell(ctx context.Context, me, other uuid.UUID, action string) (Told, error)
	// MayMessage asks other's home whether me may start a DM with them, or
	// add them to a group DM, under their settings; ErrNotAllowed when
	// not. remote is false, and nothing is asked, for this instance's own
	// users.
	MayMessage(ctx context.Context, me, other uuid.UUID) (remote bool, err error)
}

// Told is what telling another instance came to.
type Told struct {
	// Remote is false when other is this instance's own user.
	Remote bool
	// Relationship is me's relationship with other there afterwards.
	Relationship string
}

// NoPeers is Peers for an instance that reaches no other: every user is
// its own.
type NoPeers struct{}

// Find finds nobody.
func (NoPeers) Find(context.Context, string, string) (uuid.UUID, error) {
	return uuid.Nil, ErrUserNotFound
}

// Tell sends nothing.
func (NoPeers) Tell(context.Context, uuid.UUID, uuid.UUID, string) (Told, error) {
	return Told{}, nil
}

// MayMessage asks nobody.
func (NoPeers) MayMessage(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return false, nil
}

// remoteAddress splits "name@domain"; false for a local username.
func remoteAddress(username string) (string, string, bool) {
	name, domain, found := strings.Cut(strings.TrimPrefix(username, "@"), "@")
	return name, domain, found && name != "" && domain != ""
}

// Apply does action as me towards other, for another instance that told
// this one what its user did. me is that user's remote account here, so
// nothing is told back.
func (service *Service) Apply(ctx context.Context, me, other uuid.UUID, action string) (string, error) {
	switch action {
	case ActionRequest:
		if !service.dependencies.Limiter.Allow(me.String()) {
			return "", ErrRateLimited
		}
		return service.requestTo(ctx, me, other)
	case ActionAccept:
		return RelationshipFriend, service.Accept(ctx, me, other)
	case ActionDelete:
		return RelationshipNone, service.DeleteRequest(ctx, me, other)
	case ActionRemove:
		return RelationshipNone, service.RemoveFriend(ctx, me, other)
	case ActionBlock:
		return RelationshipBlocked, service.Block(ctx, me, other)
	case ActionUnblock:
		return RelationshipNone, service.Unblock(ctx, me, other)
	default:
		return "", ErrUnknownAction
	}
}

// tellFirst tells other's home about action before it is done here, so
// what their instance refuses is not done here either. One it reports
// as already done (nothing to accept, decline or end there) is done here
// anyway, unless it is an accept, which needs their request.
func (service *Service) tellFirst(ctx context.Context, me, other uuid.UUID, action string) error {
	_, err := service.dependencies.Peers.Tell(ctx, me, other, action)
	if errors.Is(err, ErrNotFound) && action != ActionAccept {
		return nil
	}
	return err
}

// tellAfter tells other's home about a block or unblock done here. A
// block holds here whether or not their instance hears of it.
func (service *Service) tellAfter(ctx context.Context, me, other uuid.UUID, action string) {
	_, _ = service.dependencies.Peers.Tell(ctx, me, other, action) //nolint:errcheck // best effort, see above
}
