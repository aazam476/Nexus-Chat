// Package store holds the push feature's SQL queries, compiled to Go by
// sqlc. Edit queries.sql, then run `go generate ./...` from apps/server.
package store

//go:generate go tool sqlc generate --file ../../../sqlc.yaml
