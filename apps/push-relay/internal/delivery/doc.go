// Package delivery accepts a signed batch of pushes from an instance and
// hands each one to APNs or FCM (docs/push-notifications.md §2.3–2.5).
//
// Payloads stay in memory: they are never logged or written to the
// database, and are dropped once the platform accepts them. Each push gets
// its own result, so one bad handle does not fail the batch.
//
// Start reading at [Service.Deliver].
package delivery
