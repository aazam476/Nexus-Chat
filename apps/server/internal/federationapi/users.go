package federationapi

import (
	"errors"
	"net/http"

	"github.com/jackc/pgx/v5"

	accountsstore "github.com/aazam476/nexus-chat/apps/server/internal/accounts/store"
	"github.com/aazam476/nexus-chat/apps/server/internal/identities"
	"github.com/aazam476/nexus-chat/apps/server/internal/keypackages"
	"github.com/aazam476/nexus-chat/apps/server/internal/remoteusers"
)

// localUser finds the request's {name} among this instance's own users,
// answering 404 itself when there is none.
func (handler *Handler) localUser(writer http.ResponseWriter, request *http.Request) (accountsstore.User, bool) {
	user, err := handler.dependencies.Users.GetUserByUsername(request.Context(), request.PathValue("name"))
	if errors.Is(err, pgx.ErrNoRows) || (err == nil && (user.HomeDomain != nil || user.SuspendedAt != nil)) {
		writeError(writer, http.StatusNotFound, "user_not_found", "There is no such user here.")
		return accountsstore.User{}, false
	}
	if err != nil {
		handler.fail(writer, request, err)
		return accountsstore.User{}, false
	}
	return user, true
}

// profile answers GET /users/{name}.
func (handler *Handler) profile(writer http.ResponseWriter, request *http.Request) {
	user, ok := handler.localUser(writer, request)
	if !ok {
		return
	}
	writeJSON(writer, http.StatusOK, remoteusers.Profile{Username: user.Username, DisplayName: user.DisplayName, Bio: user.Bio})
}

// identity answers GET /users/{name}/identity.
func (handler *Handler) identity(writer http.ResponseWriter, request *http.Request) {
	user, ok := handler.localUser(writer, request)
	if !ok {
		return
	}
	identity, err := handler.dependencies.Identities.Get(request.Context(), user.ID)
	if errors.Is(err, identities.ErrNotFound) {
		writeError(writer, http.StatusNotFound, "identity_not_found", "The user has not published an identity yet.")
		return
	}
	if err != nil {
		handler.fail(writer, request, err)
		return
	}
	writeJSON(writer, http.StatusOK, remoteusers.Identity{
		MasterPublicKey: identity.MasterPublicKey, SelfSigningPublicKey: identity.SelfSigningPublicKey,
		SelfSigningSignature: identity.SelfSigningSignature,
	})
}

// claim answers POST /users/{name}/key-packages:claim, limited per
// claiming instance like claims by users.
func (handler *Handler) claim(writer http.ResponseWriter, request *http.Request) {
	user, ok := handler.localUser(writer, request)
	if !ok {
		return
	}
	claimed, err := handler.dependencies.KeyPackages.ClaimAs(request.Context(), "instance:"+callerOf(request).Domain, user.ID)
	if errors.Is(err, keypackages.ErrRateLimited) {
		writeError(writer, http.StatusTooManyRequests, "rate_limited", "Too many key packages claimed; try again in a minute.")
		return
	}
	if err != nil {
		handler.fail(writer, request, err)
		return
	}
	packages := make([]remoteusers.KeyPackage, 0, len(claimed))
	for _, item := range claimed {
		packages = append(packages, remoteusers.KeyPackage{DeviceID: item.DeviceID, KeyPackage: item.KeyPackage, LastResort: item.LastResort})
	}
	writeJSON(writer, http.StatusOK, packages)
}
