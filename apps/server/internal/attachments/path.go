package attachments

import "regexp"

// transferPath matches where files are uploaded to and downloaded from.
var transferPath = regexp.MustCompile(`^/api/v1/conversations/[^/]+/attachments(/[^/]+)?$`)

// IsTransfer reports whether requests to path carry a file of up to the
// instance's attachment limit, rather than something to hold in memory.
func IsTransfer(path string) bool {
	return transferPath.MatchString(path)
}
