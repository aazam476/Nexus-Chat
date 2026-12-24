-- name: QueueEvent :exec
INSERT INTO federation_outbox (domain, usernames, event_type, data, created_at)
VALUES (sqlc.arg(domain), sqlc.arg(usernames)::text[], sqlc.arg(event_type), sqlc.arg(data), sqlc.arg(created_at));

-- name: PendingDomains :many
-- The instances that have events waiting.
SELECT DISTINCT domain FROM federation_outbox ORDER BY domain;

-- name: PendingEvents :many
-- The oldest events waiting for one instance, in the order they happened.
SELECT id, usernames, event_type, data FROM federation_outbox
WHERE domain = sqlc.arg(domain) ORDER BY id LIMIT sqlc.arg(row_limit);

-- name: DeleteDelivered :exec
DELETE FROM federation_outbox WHERE domain = sqlc.arg(domain) AND id <= sqlc.arg(last_id);

-- name: DropExpired :execrows
DELETE FROM federation_outbox WHERE created_at < sqlc.arg(before);

-- name: RemoteHomes :many
-- Where each of the given users lives, for those of other instances.
SELECT id, home_domain::text AS home_domain, split_part(username, '@', 1) AS name
FROM users WHERE id = ANY(sqlc.arg(ids)::uuid[]) AND home_domain IS NOT NULL;

-- name: RecordUserInstance :exec
-- Notes that a local user used a server on domain.
INSERT INTO federation_user_instances (user_id, domain, last_used_at) VALUES (sqlc.arg(user_id), sqlc.arg(domain), sqlc.arg(now))
ON CONFLICT (user_id, domain) DO UPDATE SET last_used_at = EXCLUDED.last_used_at;

-- name: LocalRecipients :many
-- Which of the named local users have used servers on domain: the only
-- ones its events may reach.
SELECT u.id, u.username FROM users u
JOIN federation_user_instances i ON i.user_id = u.id AND i.domain = sqlc.arg(domain)
WHERE u.username = ANY(sqlc.arg(usernames)::text[]) AND u.home_domain IS NULL AND u.suspended_at IS NULL;

-- name: UserInstances :many
SELECT domain FROM federation_user_instances WHERE user_id = sqlc.arg(user_id) ORDER BY domain;
