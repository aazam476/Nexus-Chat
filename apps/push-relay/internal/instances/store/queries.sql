-- name: InstanceByKey :one
SELECT * FROM instances WHERE public_key = $1;

-- name: InstanceByDomain :one
SELECT * FROM instances WHERE domain = $1;

-- name: InsertInstance :one
INSERT INTO instances (id, domain, public_key, registered_at, updated_at)
VALUES ($1, $2, $3, $4, $4)
RETURNING *;

-- name: ReplaceInstanceKey :one
-- A new key for a known domain drops the handles bound to the old key: they
-- were registered by devices that trusted the old key.
UPDATE instances SET public_key = $2, updated_at = $3 WHERE id = $1
RETURNING *;

-- name: DeleteInstanceHandles :exec
DELETE FROM handles WHERE instance_id = $1;

-- name: BlockFor :one
-- The block that applies to a key or domain, if any. The key block comes
-- first when both exist.
SELECT * FROM blocks
WHERE (kind = 'key' AND value = sqlc.arg(key)::text)
   OR (kind = 'domain' AND value = sqlc.arg(domain)::text)
ORDER BY kind DESC
LIMIT 1;

-- name: InsertBlock :exec
INSERT INTO blocks (kind, value, reason, blocked_at)
VALUES ($1, $2, $3, $4)
ON CONFLICT (kind, value) DO UPDATE SET reason = EXCLUDED.reason;

-- name: DeleteBlock :execrows
DELETE FROM blocks WHERE kind = $1 AND value = $2;

-- name: Blocks :many
SELECT * FROM blocks ORDER BY blocked_at, kind, value;
