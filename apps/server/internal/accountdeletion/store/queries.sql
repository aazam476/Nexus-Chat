-- Scheduled deletions

-- name: ScheduleDeletion :one
-- Schedules the deletion, or returns the one already scheduled.
INSERT INTO account_deletions (user_id, requested_at, purge_after) VALUES ($1, $2, $3)
ON CONFLICT (user_id) DO UPDATE SET user_id = EXCLUDED.user_id
RETURNING *;

-- name: GetDeletion :one
SELECT * FROM account_deletions WHERE user_id = $1;

-- name: CancelDeletion :execrows
DELETE FROM account_deletions WHERE user_id = $1;

-- name: DueDeletions :many
SELECT user_id FROM account_deletions WHERE purge_after <= $1 ORDER BY purge_after LIMIT $2;

-- name: IsInstanceAdmin :one
SELECT is_instance_admin FROM users WHERE id = $1;

-- name: OtherAdmins :one
-- Instance admins other than this user who are not being deleted.
SELECT count(*) FROM users u
WHERE u.is_instance_admin AND u.id <> $1 AND u.home_domain IS NULL
  AND NOT EXISTS (SELECT 1 FROM account_deletions d WHERE d.user_id = u.id);

-- name: OwnsServers :one
SELECT EXISTS (SELECT 1 FROM servers WHERE owner_id = $1);

-- Purging

-- name: LocalUserForPurge :one
SELECT username, avatar_id FROM users WHERE id = $1 AND home_domain IS NULL;

-- name: KnownPeers :many
-- Every instance that may hold a remote account for a local user.
SELECT home_domain::text AS domain FROM users WHERE home_domain IS NOT NULL
UNION
SELECT domain FROM federation_user_instances
ORDER BY domain;

-- name: DeleteUser :execrows
DELETE FROM users WHERE id = $1;

-- Deletion notices for other instances

-- name: QueueNotice :exec
INSERT INTO federation_deletion_notices (domain, username, created_at, next_attempt_at) VALUES ($1, $2, $3, $3)
ON CONFLICT DO NOTHING;

-- name: DueNotices :many
SELECT * FROM federation_deletion_notices WHERE next_attempt_at <= $1 ORDER BY next_attempt_at LIMIT $2;

-- name: DeleteNotice :exec
DELETE FROM federation_deletion_notices WHERE domain = $1 AND username = $2;

-- name: PostponeNotice :exec
UPDATE federation_deletion_notices SET attempts = attempts + 1, next_attempt_at = $3 WHERE domain = $1 AND username = $2;

-- name: DropExpiredNotices :execrows
DELETE FROM federation_deletion_notices WHERE created_at < $1;

-- Notices from other instances

-- name: DeleteRemoteUser :execrows
DELETE FROM users WHERE home_domain = $1 AND username = $2;
