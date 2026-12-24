// Package federationapi serves /federation/v1, the API other instances
// call (docs/federation-protocol.md §6). Every request is verified first:
// the admin's federation policy, the sending instance's signature and the
// replay cache. This instance answers there for its own users only.
package federationapi
