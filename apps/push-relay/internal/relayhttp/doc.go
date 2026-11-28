// Package relayhttp serves the relay's HTTP API (api/openapi.yaml). The
// handlers only translate between HTTP and the feature services
// (instances, handles, delivery); the rules live in those packages.
//
// Signed requests are checked in [verifySignatures] before any handler
// runs, so a handler that needs the sending instance reads it from the
// context and never parses signatures itself.
//
// Start reading at [New].
package relayhttp
