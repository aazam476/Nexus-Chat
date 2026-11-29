-- name: SaveRegistration :exec
-- Replacing a relay handle queues the old one for deletion at the relay
-- (the push_registrations_deleted trigger).
INSERT INTO push_registrations (session_id, user_id, kind, handle, endpoint, p256dh, auth, created_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
ON CONFLICT (session_id) DO UPDATE
SET kind = EXCLUDED.kind, handle = EXCLUDED.handle, endpoint = EXCLUDED.endpoint,
    p256dh = EXCLUDED.p256dh, auth = EXCLUDED.auth, created_at = EXCLUDED.created_at;

-- name: DeleteRegistration :exec
DELETE FROM push_registrations WHERE session_id = $1;

-- name: DeleteRegistrationsWithHandle :exec
-- The relay no longer knows the handle. The trigger queues it for deletion
-- all the same; the caller then drops it from the queue.
DELETE FROM push_registrations WHERE handle = $1;

-- name: DeleteRegistrationsWithEndpoint :exec
DELETE FROM push_registrations WHERE endpoint = $1;

-- name: DeleteRelayRegistrations :exec
-- The admin stopped using the relay.
DELETE FROM push_registrations WHERE kind = 'relay';

-- name: RegistrationsOf :many
SELECT * FROM push_registrations WHERE user_id = ANY(sqlc.arg(user_ids)::uuid[]);

-- name: Preferences :one
SELECT * FROM notification_preferences WHERE user_id = $1;

-- name: SavePreferences :exec
INSERT INTO notification_preferences (user_id, dnd, show_preview) VALUES ($1, $2, $3)
ON CONFLICT (user_id) DO UPDATE SET dnd = EXCLUDED.dnd, show_preview = EXCLUDED.show_preview;

-- name: Scopes :many
SELECT * FROM notification_scopes WHERE user_id = $1 ORDER BY scope_kind, scope_id;

-- name: SaveScope :exec
INSERT INTO notification_scopes (user_id, scope_kind, scope_id, level, muted_until)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (user_id, scope_kind, scope_id) DO UPDATE
SET level = EXCLUDED.level, muted_until = EXCLUDED.muted_until;

-- name: DeleteScope :exec
DELETE FROM notification_scopes WHERE user_id = $1 AND scope_kind = $2 AND scope_id = $3;

-- name: DoNotDisturb :many
SELECT user_id FROM notification_preferences
WHERE dnd AND user_id = ANY(sqlc.arg(user_ids)::uuid[]);

-- name: ScopesFor :many
-- The settings of these users for any of these scopes (a message's
-- conversation, server, channel and thread).
SELECT * FROM notification_scopes
WHERE user_id = ANY(sqlc.arg(user_ids)::uuid[]) AND scope_id = ANY(sqlc.arg(scope_ids)::uuid[]);

-- name: ChannelServer :one
SELECT server_id FROM server_channels WHERE id = $1;

-- name: QueuedHandleDeletions :many
SELECT handle FROM push_handle_deletions ORDER BY queued_at LIMIT $1;

-- name: DeleteQueuedHandle :exec
DELETE FROM push_handle_deletions WHERE handle = $1;
