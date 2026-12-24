package federationapi

import (
	"context"
	"net/http"

	accountrules "github.com/aazam476/nexus-chat/apps/server/internal/accounts"
)

// Deletions drops remote accounts whose home instance deleted the user.
type Deletions interface {
	RemoteDeleted(ctx context.Context, domain, name string) error
}

// deleted answers POST /users/{name}/deleted from the user's home
// instance: the user's account there is gone, so their remote account here
// goes too. It answers 204 whether or not the account was known, so the
// home instance can resend.
func (handler *Handler) deleted(writer http.ResponseWriter, request *http.Request) {
	caller := callerOf(request)
	name := request.PathValue("name")
	if !accountrules.ValidUsername(name) {
		writeError(writer, http.StatusNotFound, "user_not_found", "There is no such user.")
		return
	}
	if err := handler.dependencies.Deletions.RemoteDeleted(request.Context(), caller.Domain, name); err != nil {
		handler.fail(writer, request, err)
		return
	}
	writer.WriteHeader(http.StatusNoContent)
}
