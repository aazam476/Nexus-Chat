package relayhttp

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"
	"strconv"
	"time"

	"github.com/aazam476/nexus-chat/apps/push-relay/internal/api"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/handles"
	"github.com/aazam476/nexus-chat/apps/push-relay/internal/instances"
	"github.com/aazam476/nexus-chat/libs/httpsignature"
)

// problemWriter writes error responses the strict handler cannot.
type problemWriter struct {
	logger *slog.Logger
}

func writeProblem(writer http.ResponseWriter, status int, problem api.Problem) {
	writer.Header().Set("Content-Type", "application/json")
	writer.WriteHeader(status)
	// A write error means the client went away; nobody is left to tell.
	_ = json.NewEncoder(writer).Encode(problem)
}

func (problemWriter) badRequest(writer http.ResponseWriter, _ *http.Request, err error) {
	writeProblem(writer, http.StatusBadRequest, api.Problem{Error: "invalid_request", Message: err.Error()})
}

func (problems problemWriter) internalError(writer http.ResponseWriter, request *http.Request, err error) {
	problems.logger.ErrorContext(request.Context(), "request failed", slog.String("error", err.Error()))
	writeProblem(writer, http.StatusInternalServerError, api.Problem{Error: "internal", Message: "The relay could not finish the request."})
}

// signature refuses a request whose signature does not verify.
func (problems problemWriter) signature(writer http.ResponseWriter, request *http.Request, err error) {
	switch {
	case errors.Is(err, httpsignature.ErrUnknownKey):
		writeProblem(writer, http.StatusUnauthorized, problem("instance_unknown", instances.ErrInstanceUnknown))
	case errors.Is(err, httpsignature.ErrInvalid), errors.Is(err, httpsignature.ErrUnsigned):
		writeProblem(writer, http.StatusUnauthorized, problem("signature_invalid", err))
	default:
		problems.internalError(writer, request, err)
	}
}

func problem(code string, err error) api.Problem {
	return api.Problem{Error: code, Message: err.Error()}
}

// blockedProblem carries the operator's reason to the instance's Admin panel.
func blockedProblem(blocked instances.BlockedError) api.Problem {
	reason := blocked.Reason
	return api.Problem{Error: "instance_blocked", Message: blocked.Error(), Reason: &reason}
}

func rateLimited(wait time.Duration) api.RateLimitedJSONResponse {
	seconds := retryAfterSeconds(wait)
	return api.RateLimitedJSONResponse{
		Body:    api.Problem{Error: "rate_limited", Message: "Too many requests; try again in " + strconv.Itoa(seconds) + " s."},
		Headers: api.RateLimitedResponseHeaders{RetryAfter: &seconds},
	}
}

// retryAfterSeconds rounds a wait up to whole seconds.
func retryAfterSeconds(wait time.Duration) int {
	return int((wait + time.Second - 1) / time.Second)
}

// codeFor returns the stable code for a known service error, or "".
func codeFor(err error) string {
	codes := []struct {
		err  error
		code string
	}{
		{instances.ErrDomainInvalid, "domain_invalid"},
		{instances.ErrKeyInvalid, "key_invalid"},
		{instances.ErrProofInvalid, "proof_invalid"},
		{instances.ErrProofStale, "proof_stale"},
		{instances.ErrKeyNotPublished, "key_not_published"},
		{instances.ErrKeyInUse, "key_in_use"},
		{instances.ErrInstanceUnknown, "instance_unknown"},
		{handles.ErrAppUnknown, "app_unknown"},
		{handles.ErrTokenInvalid, "token_invalid"},
		{handles.ErrHandleUnknown, "handle_unknown"},
	}
	for _, known := range codes {
		if errors.Is(err, known.err) {
			return known.code
		}
	}
	return ""
}
