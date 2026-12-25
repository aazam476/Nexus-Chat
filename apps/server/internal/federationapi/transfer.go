package federationapi

import (
	"crypto/sha256"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"strings"

	"github.com/google/uuid"

	"github.com/aazam476/nexus-chat/apps/server/internal/attachments"
	"github.com/aazam476/nexus-chat/apps/server/internal/federation"
)

// Files are what the relay needs to pass on files that devices send to
// other instances.
type Files struct {
	// Directory is where a file waits until all of it is here.
	Directory string
	// Limits gives this instance's attachment limit. It applies to files its
	// users send elsewhere too, on top of the other instance's own.
	Limits attachments.Limits
	// Limiter bounds how many files a user sends.
	Limiter interface{ Allow(key string) bool }
}

// ServedPath is the path of the API request that request is, or that it
// carries: for the relay the one after /federated/{domain}, and for an act
// request the one it names.
func ServedPath(request *http.Request) string {
	path := request.URL.Path
	if path == actRoute {
		served, _, _ := strings.Cut(request.URL.Query().Get(actPath), "?")
		return served
	}
	if relayed, found := strings.CutPrefix(path, ProxyPrefix); found {
		_, served, _ := strings.Cut(relayed, "/")
		return "/" + served
	}
	return path
}

// sendsFile reports whether method and path upload a file.
func sendsFile(method, path string) bool {
	return method == http.MethodPost && attachments.IsTransfer(path)
}

// receive takes in the file a device sends to another instance, answering
// itself when it cannot. The file waits on disk, because the request to the
// other instance is signed over its digest, which is known only at its end.
// The caller calls the returned function when done with it.
func (proxy *Proxy) receive(writer http.ResponseWriter, request *http.Request, userID uuid.UUID) (*federation.File, func()) {
	files := proxy.dependencies.Files
	limit, err := files.Limits.AttachmentMaxBytes(request.Context())
	if err != nil {
		proxy.fail(writer, request, err)
		return nil, nil
	}
	allowed := attachments.CiphertextAllowance(limit)
	if request.ContentLength > allowed {
		tooLarge(writer)
		return nil, nil
	}
	if !files.Limiter.Allow(userID.String()) {
		writeError(writer, http.StatusTooManyRequests, "rate_limited", "Too many uploads; wait a minute.")
		return nil, nil
	}
	waiting, err := nameless(files.Directory)
	if err != nil {
		proxy.fail(writer, request, err)
		return nil, nil
	}
	remove := func() { _ = waiting.Close() }
	digest := sha256.New()
	size, err := io.Copy(io.MultiWriter(waiting, digest), io.LimitReader(request.Body, allowed+1))
	if err != nil || size > allowed {
		remove()
		if err == nil {
			tooLarge(writer)
			return nil, nil
		}
		writeError(writer, http.StatusBadRequest, "upload_failed", "The upload did not arrive in full.")
		return nil, nil
	}
	return &federation.File{Content: waiting, Size: size, SHA256: [sha256.Size]byte(digest.Sum(nil))}, remove
}

func tooLarge(writer http.ResponseWriter) {
	writeError(writer, http.StatusRequestEntityTooLarge, "attachment_too_large", "The file is larger than your instance allows.")
}

// nameless opens a new file in directory that has no name any more, so it
// is gone once closed, even if the server stops first.
func nameless(directory string) (*os.File, error) {
	if err := os.MkdirAll(directory, 0o700); err != nil {
		return nil, fmt.Errorf("creating the folder for files on their way: %w", err)
	}
	file, err := os.CreateTemp(directory, "relay-*.tmp")
	if err != nil {
		return nil, fmt.Errorf("creating a file on its way: %w", err)
	}
	if err := os.Remove(file.Name()); err != nil {
		_ = file.Close()
		return nil, fmt.Errorf("unnaming a file on its way: %w", err)
	}
	return file, nil
}

// fail answers an unexpected error.
func (proxy *Proxy) fail(writer http.ResponseWriter, request *http.Request, err error) {
	proxy.dependencies.Logger.ErrorContext(request.Context(), "federated request failed", slog.Any("error", err))
	writeError(writer, http.StatusInternalServerError, "internal_error", "Something went wrong on the server.")
}
