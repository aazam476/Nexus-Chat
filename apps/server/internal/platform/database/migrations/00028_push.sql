-- +goose Up

-- Where each device (session) receives pushes (docs/push-notifications.md).
-- A device has at most one registration: a relay handle (store apps) or a
-- Web Push subscription (browsers, and Android through a UnifiedPush
-- distributor). Logging out deletes the session and with it the row.
CREATE TABLE push_registrations (
    session_id uuid PRIMARY KEY REFERENCES sessions (id) ON DELETE CASCADE,
    user_id    uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    kind       text NOT NULL CHECK (kind IN ('relay', 'webpush')),
    -- The relay handle; set when kind = 'relay'.
    handle     text CHECK (handle IS NULL OR char_length(handle) <= 64),
    -- The Web Push subscription (RFC 8030 endpoint, RFC 8291 keys); set
    -- when kind = 'webpush'.
    endpoint   text CHECK (endpoint IS NULL OR char_length(endpoint) <= 2048),
    p256dh     bytea CHECK (p256dh IS NULL OR octet_length(p256dh) = 65),
    auth       bytea CHECK (auth IS NULL OR octet_length(auth) = 16),
    created_at timestamptz NOT NULL,
    CHECK ((kind = 'relay') = (handle IS NOT NULL)),
    CHECK ((kind = 'webpush') = (endpoint IS NOT NULL AND p256dh IS NOT NULL AND auth IS NOT NULL))
);

CREATE INDEX push_registrations_user ON push_registrations (user_id);

-- Relay handles that must be deleted at the relay (§2.6). A trigger fills it
-- whenever a relay registration goes away, however that happens (logout,
-- session revoked, account deleted, a new registration replacing it), and
-- a worker sends the signed deletions.
CREATE TABLE push_handle_deletions (
    handle    text PRIMARY KEY,
    queued_at timestamptz NOT NULL DEFAULT now()
);

-- +goose StatementBegin
CREATE FUNCTION queue_push_handle_deletion() RETURNS trigger AS $$
BEGIN
    IF OLD.handle IS NOT NULL AND (TG_OP = 'DELETE' OR NEW.handle IS DISTINCT FROM OLD.handle) THEN
        INSERT INTO push_handle_deletions (handle) VALUES (OLD.handle) ON CONFLICT DO NOTHING;
    END IF;
    RETURN NULL;
END;
$$ LANGUAGE plpgsql;
-- +goose StatementEnd

CREATE TRIGGER push_registrations_deleted
    AFTER DELETE OR UPDATE ON push_registrations
    FOR EACH ROW EXECUTE FUNCTION queue_push_handle_deletion();

-- A user's notification preferences (spec §4.10 per-user settings).
CREATE TABLE notification_preferences (
    user_id      uuid PRIMARY KEY REFERENCES users (id) ON DELETE CASCADE,
    -- Do not disturb: no pushes at all while on.
    dnd          boolean NOT NULL DEFAULT false,
    -- Applied by the device after decrypting; the instance only stores it.
    show_preview boolean NOT NULL DEFAULT true
);

-- Per-scope levels: a DM or group (conversation), a server, a channel or a
-- thread. "mentions" is applied by the device, which alone can read the
-- message; "nothing" and mutes are applied by the instance before sending.
CREATE TABLE notification_scopes (
    user_id     uuid NOT NULL REFERENCES users (id) ON DELETE CASCADE,
    scope_kind  text NOT NULL CHECK (scope_kind IN ('conversation', 'server', 'channel', 'thread')),
    scope_id    uuid NOT NULL,
    level       text NOT NULL CHECK (level IN ('all', 'mentions', 'nothing')),
    muted_until timestamptz,
    PRIMARY KEY (user_id, scope_kind, scope_id)
);

-- +goose Down
DROP TABLE notification_scopes;
DROP TABLE notification_preferences;
DROP TRIGGER push_registrations_deleted ON push_registrations;
DROP FUNCTION queue_push_handle_deletion();
DROP TABLE push_handle_deletions;
DROP TABLE push_registrations;
