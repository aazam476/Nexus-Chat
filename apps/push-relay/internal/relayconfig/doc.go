// Package relayconfig reads the push relay's settings from environment
// variables. Start reading at [Load].
//
// The relay is operated by the project publisher, not by instance admins, so
// it has its own small configuration separate from the chat server's. The
// variables are listed in apps/push-relay/README.md.
package relayconfig
