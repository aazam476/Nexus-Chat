package realtime

import (
	"context"
	"encoding/json"

	"github.com/google/uuid"
)

// SendToUsers queues an event for every connected device of each user.
// Users with no device connected get nothing; they fetch the current state
// over HTTP when they next connect. Other instances' users, who never
// connect here, get it through their home instance.
func (hub *Hub) SendToUsers(userIDs []uuid.UUID, eventType string, data any) {
	hub.mutex.Lock()
	var away []uuid.UUID
	for _, userID := range userIDs {
		if state, found := hub.users[userID]; found {
			hub.sendLocked(state, eventType, data)
		} else {
			away = append(away, userID)
		}
	}
	remote := hub.remote
	hub.mutex.Unlock()
	if remote != nil && len(away) > 0 {
		remote.Forward(away, eventType, data)
	}
}

type federatedEventData struct {
	// Domain is the instance the event comes from.
	Domain string          `json:"domain"`
	Type   string          `json:"type"`
	Data   json.RawMessage `json:"data"`
}

// DeliverFederated hands an event from a server on origin to the devices
// of local users, tagged with origin so they ask it, not this instance.
func (hub *Hub) DeliverFederated(userIDs []uuid.UUID, origin, eventType string, data json.RawMessage) {
	hub.mutex.Lock()
	defer hub.mutex.Unlock()
	for _, userID := range userIDs {
		if state, found := hub.users[userID]; found {
			hub.sendLocked(state, TypeFederatedEvent, federatedEventData{Domain: origin, Type: eventType, Data: data})
		}
	}
}

type relationshipData struct {
	UserID       uuid.UUID `json:"userId"`
	Relationship string    `json:"relationship"`
}

// RelationshipChanged tells userID's devices how they now stand towards
// otherID. It implements social.Notifier.
func (hub *Hub) RelationshipChanged(_ context.Context, userID uuid.UUID, otherID uuid.UUID, relationship string) {
	hub.SendToUsers([]uuid.UUID{userID}, TypeRelationshipUpdate, relationshipData{UserID: otherID, Relationship: relationship})
}

type conversationData struct {
	ConversationID uuid.UUID `json:"conversationId"`
}

type serverData struct {
	ServerID uuid.UUID `json:"serverId"`
}

// ServerChanged tells members that something about a server changed; they
// fetch it again. It implements servers.Notifier.
func (hub *Hub) ServerChanged(_ context.Context, userIDs []uuid.UUID, serverID uuid.UUID) {
	hub.SendToUsers(userIDs, TypeServerUpdate, serverData{ServerID: serverID})
}

type messagesData struct {
	ConversationID uuid.UUID `json:"conversationId"`
	LastID         int64     `json:"lastId"`
}

// ConversationChanged tells members that a conversation's name or
// members changed; they fetch it again. It implements conversations.Notifier.
func (hub *Hub) ConversationChanged(_ context.Context, userIDs []uuid.UUID, conversationID uuid.UUID) {
	hub.SendToUsers(userIDs, TypeConversationUpdate, conversationData{ConversationID: conversationID})
}

// MessagesArrived tells members that a conversation has MLS messages up to
// lastID; they fetch what they miss. It implements delivery.Notifier.
func (hub *Hub) MessagesArrived(_ context.Context, userIDs []uuid.UUID, conversationID uuid.UUID, lastID int64) {
	hub.SendToUsers(userIDs, TypeMlsMessages, messagesData{ConversationID: conversationID, LastID: lastID})
}

type channelReadData struct {
	ChannelID  uuid.UUID `json:"channelId"`
	LastReadID int64     `json:"lastReadId"`
}

// ChannelReadChanged tells the user's devices how far they have now read
// a server channel.
func (hub *Hub) ChannelReadChanged(_ context.Context, userID uuid.UUID, channelID uuid.UUID, lastReadID int64) {
	hub.SendToUsers([]uuid.UUID{userID}, TypeReadUpdate, channelReadData{ChannelID: channelID, LastReadID: lastReadID})
}

type readData struct {
	ConversationID uuid.UUID `json:"conversationId"`
	LastReadID     int64     `json:"lastReadId"`
}

// ReadChanged tells the user's devices how far they have now read the
// conversation, so every device clears the same unread markers.
func (hub *Hub) ReadChanged(_ context.Context, userID uuid.UUID, conversationID uuid.UUID, lastReadID int64) {
	hub.SendToUsers([]uuid.UUID{userID}, TypeReadUpdate, readData{ConversationID: conversationID, LastReadID: lastReadID})
}
