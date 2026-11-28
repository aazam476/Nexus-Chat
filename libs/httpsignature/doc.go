// Package httpsignature is the one HTTP message signature profile Nexus
// Chat uses between servers: instances signing pushes to the relay
// (docs/push-notifications.md §2.3) and, later, federation requests. It is
// RFC 9421 with Ed25519 over the method, authority, path and the body's
// RFC 9530 Content-Digest (SHA-256), with a `created` time that must be
// within five minutes of the verifier's clock. The signature is named
// "nexus" and its keyid says whose key signed it.
//
// The signing itself is github.com/yaronf/httpsign; this package only
// fixes the profile so every caller signs and verifies the same way.
package httpsignature
