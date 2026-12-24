package servers

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTheOwnerGivesTheServerToAMember(t *testing.T) {
	f := newFixture(t)
	ada, bob, eve := f.user(t, "ada"), f.user(t, "bob"), f.user(t, "eve")
	details := f.server(t, ada, bob)
	scope := Scope{details.Server.ID, ada}

	require.ErrorIs(t, f.service.TransferOwnership(t.Context(), Scope{details.Server.ID, bob}, bob), ErrForbidden, "only the owner")
	require.ErrorIs(t, f.service.TransferOwnership(t.Context(), scope, eve), ErrNoMember)
	require.ErrorIs(t, f.service.TransferOwnership(t.Context(), scope, ada), ErrCannotOwn)

	owned, err := f.service.OwnedBy(t.Context(), ada)
	require.NoError(t, err)
	assert.Equal(t, []Owned{{ID: details.Server.ID, Name: "Book club"}}, owned)

	require.NoError(t, f.service.TransferOwnership(t.Context(), scope, bob))
	after, err := f.service.Details(t.Context(), Scope{details.Server.ID, bob})
	require.NoError(t, err)
	assert.Equal(t, bob, after.Server.OwnerID)
	owned, err = f.service.OwnedBy(t.Context(), ada)
	require.NoError(t, err)
	assert.Empty(t, owned)
	require.NoError(t, f.service.Leave(t.Context(), scope), "the old owner can leave now")

	log, err := f.service.AuditLog(t.Context(), Scope{details.Server.ID, bob}, AuditFilter{Action: "server"})
	require.NoError(t, err)
	require.NotEmpty(t, log)
	assert.Equal(t, ActionServerTransfer, log[0].Action)
}

func TestAServerCannotGoToARemoteAccountOrOneBeingDeleted(t *testing.T) {
	f := newFixture(t)
	ada, bob, cyd := f.user(t, "ada"), f.user(t, "bob"), f.user(t, "cyd")
	details := f.server(t, ada, bob, cyd)
	scope := Scope{details.Server.ID, ada}
	_, err := f.pool.Exec(t.Context(), `INSERT INTO account_deletions (user_id, requested_at, purge_after) VALUES ($1, now(), now() + interval '1 day')`, bob)
	require.NoError(t, err)
	_, err = f.pool.Exec(t.Context(), `UPDATE users SET username = 'cyd@remote.example', home_domain = 'remote.example', password_hash = NULL WHERE id = $1`, cyd)
	require.NoError(t, err)

	require.ErrorIs(t, f.service.TransferOwnership(t.Context(), scope, bob), ErrCannotOwn)
	require.ErrorIs(t, f.service.TransferOwnership(t.Context(), scope, cyd), ErrCannotOwn)
}
