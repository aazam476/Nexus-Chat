package httpserver

import (
	"net/http"
	"time"

	"github.com/aazam476/nexus-chat/apps/server/internal/attachments"
	"github.com/aazam476/nexus-chat/apps/server/internal/federationapi"
)

// MaximumRequestBody is the largest request body the server reads: room
// for an 8 MiB avatar or a 1 MiB backup blob in base64, with margin.
// Without a limit, a client could make a handler read without end.
const MaximumRequestBody = 16 << 20

// transferTime is how long an attachment upload or download may take: a
// file at the 4 GiB maximum over a slow connection.
const transferTime = time.Hour

// limitRequestBodies stops reading a body after MaximumRequestBody bytes;
// the handler then fails to decode it and answers 400. Files on their way
// from or to a device, or between instances, get an hour rather than the
// server's usual minute. The attachments feature and the relay check them
// against the instance's attachment limit as they stream to disk, once they
// know who sends them.
func limitRequestBodies(next http.Handler) http.Handler {
	return http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if attachments.IsTransfer(federationapi.ServedPath(request)) {
			deadline := time.Now().Add(transferTime)
			controller := http.NewResponseController(writer)
			// Test recorders cannot set deadlines; real connections can.
			_ = controller.SetReadDeadline(deadline)
			_ = controller.SetWriteDeadline(deadline)
		} else {
			request.Body = http.MaxBytesReader(writer, request.Body, MaximumRequestBody)
		}
		next.ServeHTTP(writer, request)
	})
}
