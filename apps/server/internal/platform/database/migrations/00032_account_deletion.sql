-- +goose Up
-- Accounts their owners asked to delete. The account keeps working until
-- purge_after, so its owner can change their mind; then the purger removes
-- the user row, and everything that belongs to it goes with it.
CREATE TABLE account_deletions (
    user_id      uuid        PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    requested_at timestamptz NOT NULL,
    purge_after  timestamptz NOT NULL CHECK (purge_after > requested_at)
);
CREATE INDEX account_deletions_purge_after ON account_deletions (purge_after);

-- "This user was deleted", waiting to be sent to each instance that may
-- hold a remote account for them (POST /users/{name}/deleted). Rows leave
-- when the peer accepts, or after 30 days of failures.
CREATE TABLE federation_deletion_notices (
    domain          text        NOT NULL,
    username        text        NOT NULL,
    created_at      timestamptz NOT NULL,
    attempts        integer     NOT NULL DEFAULT 0,
    next_attempt_at timestamptz NOT NULL,
    PRIMARY KEY (domain, username)
);
CREATE INDEX federation_deletion_notices_due ON federation_deletion_notices (next_attempt_at);

-- +goose Down
DROP TABLE federation_deletion_notices;
DROP TABLE account_deletions;
