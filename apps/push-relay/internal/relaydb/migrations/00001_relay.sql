-- +goose Up

-- Instances that registered their push key (docs/push-notifications.md §2.1).
-- A domain has one current key; registering a new key for the domain
-- replaces the old one once the domain's .well-known lists the new key.
CREATE TABLE instances (
    id            uuid PRIMARY KEY,
    domain        text NOT NULL UNIQUE,
    public_key    bytea NOT NULL UNIQUE CHECK (length(public_key) = 32),
    registered_at timestamptz NOT NULL,
    updated_at    timestamptz NOT NULL
);

-- Operator blocklist (spec §4.10 step 7). A block names either an instance
-- key or a domain, so a blocked domain cannot come back with a new key.
CREATE TABLE blocks (
    kind       text NOT NULL CHECK (kind IN ('key', 'domain')),
    value      text NOT NULL,
    reason     text NOT NULL,
    blocked_at timestamptz NOT NULL,
    PRIMARY KEY (kind, value)
);

-- Device handles (§2.2). Only hashes of the handle and its secret are kept,
-- so a database leak gives no usable handle. The push token is encrypted
-- with AES-256-GCM; token_hash finds duplicates and invalid tokens without
-- decrypting every row.
CREATE TABLE handles (
    handle_hash  bytea PRIMARY KEY CHECK (length(handle_hash) = 32),
    secret_hash  bytea NOT NULL CHECK (length(secret_hash) = 32),
    instance_id  uuid NOT NULL REFERENCES instances (id) ON DELETE CASCADE,
    platform     text NOT NULL CHECK (platform IN ('apns', 'fcm')),
    app_id       text NOT NULL,
    token_hash   bytea NOT NULL CHECK (length(token_hash) = 32),
    sealed_token bytea NOT NULL,
    created_at   timestamptz NOT NULL,
    last_used_at timestamptz NOT NULL
);

CREATE INDEX handles_instance ON handles (instance_id);
CREATE INDEX handles_token ON handles (token_hash);
CREATE INDEX handles_last_used ON handles (last_used_at);

-- +goose Down
DROP TABLE handles;
DROP TABLE blocks;
DROP TABLE instances;
