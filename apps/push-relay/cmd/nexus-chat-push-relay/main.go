// Command nexus-chat-push-relay forwards opaque push payloads from Nexus
// Chat instances to APNs and FCM (docs/push-notifications.md).
//
// With no arguments it serves the relay API. The operator commands manage
// the blocklist (spec §4.10 step 7):
//
//	nexus-chat-push-relay block key|domain VALUE REASON...
//	nexus-chat-push-relay unblock key|domain VALUE
//	nexus-chat-push-relay blocks
//
// Read this file first, then serve.go and internal/relayconfig.
package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/aazam476/nexus-chat/apps/push-relay/internal/relayconfig"
)

func main() {
	os.Exit(runMain(os.Args[1:], os.Getenv, os.Stdout, os.Stderr))
}

// runMain runs the relay or an operator command and returns the process
// exit code. It is separate from main so tests can call it.
func runMain(args []string, getenv relayconfig.Getenv, output io.Writer, errorOutput io.Writer) int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	var err error
	if len(args) == 0 || args[0] == "serve" {
		err = run(ctx, getenv, output)
	} else {
		err = operate(ctx, args, getenv, output)
	}
	if err != nil {
		// If stderr itself is broken there is nowhere left to report to.
		_, _ = fmt.Fprintln(errorOutput, "nexus-chat-push-relay:", err)
		return 1
	}
	return 0
}
