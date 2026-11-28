// Package api holds the relay's HTTP types and server interface, generated
// from api/openapi.yaml. Edit the YAML, then run `go generate ./...` from
// apps/push-relay. The handlers live in internal/relayhttp.
package api

//go:generate go tool oapi-codegen -config ../../api/oapi-codegen.yaml ../../api/openapi.yaml
