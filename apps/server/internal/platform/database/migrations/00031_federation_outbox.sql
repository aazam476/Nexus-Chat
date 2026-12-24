-- +goose Up
-- Live events for other instances' users, waiting to be delivered to their
-- home instance (ADR 0019): one row per event and destination, with the
-- usernames there it is for. Rows leave when delivered, or after 72 hours,
-- when the home instance resyncs over the API instead.
CREATE TABLE federation_outbox (
    id         bigint      GENERATED ALWAYS AS IDENTITY PRIMARY KEY,
    domain     text        NOT NULL,
    usernames  text[]      NOT NULL CHECK (cardinality(usernames) > 0),
    event_type text        NOT NULL,
    data       jsonb       NOT NULL,
    created_at timestamptz NOT NULL
);
CREATE INDEX federation_outbox_domain ON federation_outbox (domain, id);
CREATE INDEX federation_outbox_created ON federation_outbox (created_at);

-- The instances each local user has used servers on, through
-- /federated/{domain}. Events from an instance reach only these users, and
-- their devices learn from it which instances to follow.
CREATE TABLE federation_user_instances (
    user_id      uuid        NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    domain       text        NOT NULL,
    last_used_at timestamptz NOT NULL,
    PRIMARY KEY (user_id, domain)
);
CREATE INDEX federation_user_instances_domain ON federation_user_instances (domain, user_id);

-- +goose Down
DROP TABLE federation_user_instances;
DROP TABLE federation_outbox;
