// Package handles issues the opaque handles devices give their instance in
// place of a push token (spec §4.10 step 2; docs/push-notifications.md §2.2).
//
// A handle is bound to one instance. The relay accepts a push for a handle
// only from that instance, so a leaked handle is useless to anyone else, and
// the instance never sees the raw APNs or FCM token. The relay stores only
// SHA-256 hashes of handles and their secrets, and the token encrypted.
//
// Start reading at [Service.Create], then [Service.Resolve].
package handles
