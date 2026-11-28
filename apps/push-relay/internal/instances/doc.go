// Package instances keeps the record of which Nexus Chat instances may send
// pushes, and the operator's blocklist (spec §4.10 abuse protection, steps 1
// and 7; docs/push-notifications.md §2.1).
//
// An instance registers by proving two things: it holds the private key
// (the proof signature), and it controls the domain (the domain's
// /.well-known/nexus-chat lists the same push key). Every later request is
// signed with that key, so the relay always knows which instance sent it.
//
// Start reading at [Registry.Register].
package instances
