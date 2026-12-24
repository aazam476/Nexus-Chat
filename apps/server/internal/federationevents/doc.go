// Package federationevents carries live events between instances
// (ADR 0019). Events for other instances' users go into a durable outbox
// per destination and leave as signed POST /federation/v1/events batches,
// retried with backoff from a second up to an hour, for 72 hours. Events
// arriving from another instance reach only the local users who use
// servers there, as FEDERATED_EVENT frames tagged with its domain.
package federationevents
