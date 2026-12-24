// Package federation is how this instance talks to others
// (docs/federation-protocol.md, ADR 0005, ADR 0019): it finds a peer's
// keys and API through its discovery document, signs outgoing requests
// with the instance's federation key, and verifies incoming ones against
// the admin's federation policy, the sender's published keys and a replay
// cache.
package federation
