// Package relaydb connects the relay to PostgreSQL and applies its schema
// migrations at startup. The relay stores only instance records, the
// operator blocklist and device handles (docs/push-notifications.md §3);
// payloads never reach the database.
//
// Start reading at [Open], then [Migrate].
package relaydb
