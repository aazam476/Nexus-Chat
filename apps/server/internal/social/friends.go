package social

import (
	"context"
	"errors"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/aazam476/nexus-chat/apps/server/internal/social/store"
)

// SendRequest sends a friend request to the user called username. If that
// user had already sent one to the caller, they become friends instead.
// It returns the caller's new relationship with them and their ID.
// The username may be another instance's user, as name@domain.
func (service *Service) SendRequest(ctx context.Context, me uuid.UUID, username string) (string, uuid.UUID, error) {
	if !service.dependencies.Limiter.Allow(me.String()) {
		return "", uuid.Nil, ErrRateLimited
	}
	other, err := service.recipient(ctx, username)
	if err != nil {
		return "", uuid.Nil, err
	}
	relationship, err := service.requestTo(ctx, me, other)
	return relationship, other, err
}

// requestTo sends other a friend request, or accepts theirs.
func (service *Service) requestTo(ctx context.Context, me uuid.UUID, other uuid.UUID) (string, error) {
	if me == other {
		return "", ErrSelf
	}
	outcome, err := service.mayRequest(ctx, me, other)
	switch {
	case err != nil:
		return "", err
	case outcome == theyAsked:
		return RelationshipFriend, service.Accept(ctx, me, other)
	case outcome == theirsAccepted:
		return RelationshipFriend, service.befriend(ctx, me, other)
	}
	if err := service.dependencies.Store.InsertFriendRequest(ctx, store.InsertFriendRequestParams{
		SenderID: me, RecipientID: other, CreatedAt: service.dependencies.Clock.Now(),
	}); err != nil {
		return "", err
	}
	service.notify(ctx, change{me: me, mine: RelationshipOutgoing, other: other, theirs: RelationshipIncoming})
	return RelationshipOutgoing, nil
}

// befriend records a friendship another instance made when it accepted
// a request of its user's that had not reached this one.
func (service *Service) befriend(ctx context.Context, me uuid.UUID, other uuid.UUID) error {
	now := service.dependencies.Clock.Now()
	if err := service.dependencies.Store.InsertFriendRequest(ctx, store.InsertFriendRequestParams{
		SenderID: other, RecipientID: me, CreatedAt: now,
	}); err != nil {
		return err
	}
	if _, err := service.dependencies.Store.AcceptFriendRequest(ctx, store.AcceptFriendRequestParams{
		Sender: other, Recipient: me, Now: now,
	}); err != nil {
		return err
	}
	service.notify(ctx, change{me: me, mine: RelationshipFriend, other: other, theirs: RelationshipFriend})
	return nil
}

// recipient finds the user called username, here or, for name@domain, on
// their own instance.
func (service *Service) recipient(ctx context.Context, username string) (uuid.UUID, error) {
	other, err := service.dependencies.Store.FindUserByUsername(ctx, username)
	if errors.Is(err, pgx.ErrNoRows) {
		if name, domain, remote := remoteAddress(username); remote {
			return service.dependencies.Peers.Find(ctx, domain, name)
		}
		return uuid.Nil, ErrUserNotFound
	}
	return other, err
}

// What mayRequest found: a request may be sent, other already sent one
// here, or other's instance found their request and accepted it.
const (
	mayAsk = iota
	theyAsked
	theirsAccepted
)

// mayRequest checks the caller may send other a request.
func (service *Service) mayRequest(ctx context.Context, me uuid.UUID, other uuid.UUID) (int, error) {
	current, err := service.relationship(ctx, me, other)
	if err != nil {
		return mayAsk, err
	}
	switch {
	case current.Friends:
		return mayAsk, ErrAlreadyFriends
	case current.Outgoing:
		return mayAsk, ErrAlreadyRequested
	case current.IBlocked || current.BlockedMe:
		return mayAsk, ErrNotAllowed
	case current.Incoming:
		return theyAsked, nil
	}
	return service.askTheirs(ctx, me, other)
}

// askTheirs tells another instance's user's instance of the request, which
// decides under their settings; for this instance's own users, their
// settings are applied here.
func (service *Service) askTheirs(ctx context.Context, me uuid.UUID, other uuid.UUID) (int, error) {
	told, err := service.dependencies.Peers.Tell(ctx, me, other, ActionRequest)
	switch {
	case err != nil:
		return mayAsk, err
	case told.Remote && told.Relationship == RelationshipFriend:
		return theirsAccepted, nil
	case told.Remote:
		return mayAsk, nil
	}
	return mayAsk, service.allowFriendRequest(ctx, me, other)
}

// allowFriendRequest applies the recipient's "who can send me friend requests" setting.
func (service *Service) allowFriendRequest(ctx context.Context, sender uuid.UUID, recipient uuid.UUID) error {
	privacy, err := service.dependencies.Store.GetPrivacy(ctx, recipient)
	if err != nil {
		return err
	}
	switch privacy.WhoCanFriendRequest {
	case FriendRequestsFromEveryone:
		return nil
	case FriendRequestsFromServerMembers:
		shared, err := service.dependencies.Servers.ShareAServer(ctx, sender, recipient)
		if err != nil {
			return err
		}
		if shared {
			return nil
		}
	}
	return ErrNotAllowed
}

// Accept accepts the friend request other sent to the caller.
func (service *Service) Accept(ctx context.Context, me uuid.UUID, other uuid.UUID) error {
	if err := service.expect(ctx, me, other, func(row store.RelationshipRow) bool { return row.Incoming }); err != nil {
		return err
	}
	if err := service.tellFirst(ctx, me, other, ActionAccept); err != nil {
		return err
	}
	accepted, err := service.dependencies.Store.AcceptFriendRequest(ctx, store.AcceptFriendRequestParams{
		Sender: other, Recipient: me, Now: service.dependencies.Clock.Now(),
	})
	if err != nil {
		return err
	}
	if accepted == 0 {
		return ErrNotFound
	}
	service.notify(ctx, change{me: me, mine: RelationshipFriend, other: other, theirs: RelationshipFriend})
	return nil
}

// DeleteRequest declines a request other sent to the caller, or cancels
// one the caller sent to other.
func (service *Service) DeleteRequest(ctx context.Context, me uuid.UUID, other uuid.UUID) error {
	if err := service.expect(ctx, me, other, func(row store.RelationshipRow) bool { return row.Incoming || row.Outgoing }); err != nil {
		return err
	}
	if err := service.tellFirst(ctx, me, other, ActionDelete); err != nil {
		return err
	}
	declined, err := service.dependencies.Store.DeleteFriendRequest(ctx, store.DeleteFriendRequestParams{SenderID: other, RecipientID: me})
	if err != nil {
		return err
	}
	cancelled, err := service.dependencies.Store.DeleteFriendRequest(ctx, store.DeleteFriendRequestParams{SenderID: me, RecipientID: other})
	if err != nil {
		return err
	}
	if declined+cancelled == 0 {
		return ErrNotFound
	}
	service.notify(ctx, change{me: me, mine: RelationshipNone, other: other, theirs: RelationshipNone})
	return nil
}

// RemoveFriend ends the caller's friendship with other.
func (service *Service) RemoveFriend(ctx context.Context, me uuid.UUID, other uuid.UUID) error {
	if err := service.expect(ctx, me, other, func(row store.RelationshipRow) bool { return row.Friends }); err != nil {
		return err
	}
	if err := service.tellFirst(ctx, me, other, ActionRemove); err != nil {
		return err
	}
	removed, err := service.dependencies.Store.DeleteFriendship(ctx, store.DeleteFriendshipParams{Me: me, Other: other})
	if err != nil {
		return err
	}
	if removed == 0 {
		return ErrNotFound
	}
	service.notify(ctx, change{me: me, mine: RelationshipNone, other: other, theirs: RelationshipNone})
	return nil
}

// expect returns ErrNotFound unless the caller's relationship with other
// is as holds says, so nothing is told to another instance in vain.
func (service *Service) expect(ctx context.Context, me, other uuid.UUID, holds func(store.RelationshipRow) bool) error {
	current, err := service.relationship(ctx, me, other)
	if err != nil {
		return err
	}
	if !holds(current) {
		return ErrNotFound
	}
	return nil
}

// ListFriends returns the caller's friends and pending requests.
func (service *Service) ListFriends(ctx context.Context, me uuid.UUID) (Friends, error) {
	friends, err := service.dependencies.Store.ListFriends(ctx, me)
	if err != nil {
		return Friends{}, err
	}
	incoming, err := service.dependencies.Store.ListIncomingRequests(ctx, me)
	if err != nil {
		return Friends{}, err
	}
	outgoing, err := service.dependencies.Store.ListOutgoingRequests(ctx, me)
	if err != nil {
		return Friends{}, err
	}
	result := Friends{Friends: make([]Contact, 0, len(friends)), Incoming: make([]Contact, 0, len(incoming)), Outgoing: make([]Contact, 0, len(outgoing))}
	for _, row := range friends {
		result.Friends = append(result.Friends, Contact{UserID: row.ID, Username: row.Username, DisplayName: row.DisplayName, AvatarID: row.AvatarID, Since: row.Since})
	}
	for _, row := range incoming {
		result.Incoming = append(result.Incoming, Contact{UserID: row.ID, Username: row.Username, DisplayName: row.DisplayName, AvatarID: row.AvatarID, Since: row.Since})
	}
	for _, row := range outgoing {
		result.Outgoing = append(result.Outgoing, Contact{UserID: row.ID, Username: row.Username, DisplayName: row.DisplayName, AvatarID: row.AvatarID, Since: row.Since})
	}
	return result, nil
}
