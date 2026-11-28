-- name: InsertHandle :exec
INSERT INTO handles (handle_hash, secret_hash, instance_id, platform, app_id,
                     token_hash, sealed_token, created_at, last_used_at)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $8);

-- name: DeleteDuplicateHandles :exec
-- A device that registers the same token again for the same instance
-- (reinstall, lost handle) replaces its older handle.
DELETE FROM handles WHERE instance_id = $1 AND token_hash = $2;

-- name: HandleByHash :one
SELECT * FROM handles WHERE handle_hash = $1;

-- name: ReplaceToken :execrows
UPDATE handles SET token_hash = $2, sealed_token = $3, last_used_at = $4
WHERE handle_hash = $1;

-- name: DeleteHandle :execrows
DELETE FROM handles WHERE handle_hash = $1;

-- name: DeleteHandlesWithToken :execrows
-- Apple or Google said the token is no longer valid (§2.6).
DELETE FROM handles WHERE token_hash = $1;

-- name: TouchHandle :exec
-- Written at most once a day per handle, enough for the 180-day cleanup.
UPDATE handles SET last_used_at = sqlc.arg(now)::timestamptz
WHERE handle_hash = sqlc.arg(handle_hash) AND last_used_at < sqlc.arg(now)::timestamptz - interval '1 day';

-- name: DeleteUnusedHandles :execrows
DELETE FROM handles WHERE last_used_at < $1;

-- name: CountInstanceHandles :one
SELECT count(*) FROM handles WHERE instance_id = $1;
