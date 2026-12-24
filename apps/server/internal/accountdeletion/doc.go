// Package accountdeletion deletes accounts their owners asked to delete
// (spec §4.1, docs/privacy.md): it schedules a deletion after a grace
// period, purges the account when the period ends, and tells other
// instances to drop their copies of it.
//
// Layers:
//   - service.go: scheduling, cancelling, the checks (owned servers, last admin)
//   - purge.go: the background job that removes due accounts
//   - notices.go: "this user was deleted" for other instances, both ways
//   - handler.go: the /api/v1/users/me/deletion endpoints
//   - store/: SQL queries compiled by sqlc
//
// Start reading at [Service.Schedule].
package accountdeletion
