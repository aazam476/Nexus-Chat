// Package push sends notifications to a user's devices when a message
// arrives while they are away (spec §4.10, docs/push-notifications.md).
//
// The instance has no plaintext to give: a push carries the message's
// archive copy (still encrypted with the history key) when it fits, or
// else a pointer telling the device which message to fetch. Store apps
// receive pushes through the push relay, using an opaque handle the device
// got from the relay; browsers, and Android with a UnifiedPush distributor,
// receive them through Web Push (RFC 8030, encrypted per RFC 8291).
//
// Start reading at [Service.MessageSent], then [Service.deliver].
package push
