package conversations

import (
	"context"
	"testing"

	"github.com/google/uuid"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aazam476/nexus-chat/apps/server/internal/api"
	"github.com/aazam476/nexus-chat/apps/server/internal/social"
)

// unanswered is a DM policy whose users all live on an instance that does
// not answer.
type unanswered struct{}

func (unanswered) CanDirectMessage(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return false, social.ErrPeerUnreachable
}

func (unanswered) Blocked(context.Context, uuid.UUID, uuid.UUID) (bool, error) {
	return false, nil
}

func TestTheAPIAnswersWhenAMembersInstanceDoesNotAnswer(t *testing.T) {
	f := newFixture(t)
	ada, grace, hopper, lin := f.user(t, "ada"), f.user(t, "grace"), f.user(t, "hopper"), f.user(t, "lin")
	group, err := f.service.CreateGroup(t.Context(), ada, nil, []uuid.UUID{grace, hopper})
	require.NoError(t, err)
	dependencies := f.service.dependencies
	dependencies.Policy = unanswered{}
	handler := NewHandler(NewService(dependencies))

	opened, err := handler.OpenDirectMessage(as(t, ada), api.OpenDirectMessageRequestObject{Body: &api.OpenDirectMessageJSONRequestBody{UserId: lin}})
	require.NoError(t, err)
	assert.IsType(t, api.OpenDirectMessage502JSONResponse{}, opened)
	created, err := handler.CreateGroupConversation(as(t, ada), api.CreateGroupConversationRequestObject{
		Body: &api.CreateGroupConversationJSONRequestBody{MemberIds: []uuid.UUID{grace, lin}},
	})
	require.NoError(t, err)
	assert.IsType(t, api.CreateGroupConversation502JSONResponse{}, created)
	added, err := handler.AddConversationMember(as(t, ada), api.AddConversationMemberRequestObject{
		ConversationId: group.ID, Body: &api.AddConversationMemberJSONRequestBody{UserId: lin},
	})
	require.NoError(t, err)
	assert.IsType(t, api.AddConversationMember502JSONResponse{}, added)
}
