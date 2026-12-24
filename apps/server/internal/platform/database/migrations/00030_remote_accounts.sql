-- +goose Up
-- Members from other instances (ADR 0019): a user row whose home_domain
-- names their own instance, with the username name@domain. Such an account
-- has no password and no real email (it gets one at remote.invalid, which
-- can never be delivered), and the login and password-reset lookups skip it,
-- so it can never sign in here.
ALTER TABLE users ADD COLUMN home_domain text CHECK (home_domain IS NULL OR home_domain ~ '^([a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.)+[a-z]([a-z0-9-]{0,61}[a-z0-9])?$');
-- When the profile was last fetched from the home instance.
ALTER TABLE users ADD COLUMN remote_fetched_at timestamptz;
ALTER TABLE users DROP CONSTRAINT users_username_check;
ALTER TABLE users ADD CONSTRAINT users_username_check CHECK (
    (home_domain IS NULL AND username ~ '^[a-z0-9_.]{3,32}$')
    OR (home_domain IS NOT NULL AND password_hash IS NULL AND username = split_part(username, '@', 1) || '@' || home_domain
        AND split_part(username, '@', 1) ~ '^[a-z0-9_.]{3,32}$')
);
CREATE INDEX users_home_domain ON users (home_domain) WHERE home_domain IS NOT NULL;

-- +goose Down
DROP INDEX users_home_domain;
ALTER TABLE users DROP CONSTRAINT users_username_check;
DELETE FROM users WHERE home_domain IS NOT NULL;
ALTER TABLE users ADD CONSTRAINT users_username_check CHECK (username ~ '^[a-z0-9_.]{3,32}$');
ALTER TABLE users DROP COLUMN remote_fetched_at;
ALTER TABLE users DROP COLUMN home_domain;
