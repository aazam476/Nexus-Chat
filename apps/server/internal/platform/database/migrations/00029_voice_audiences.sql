-- +goose Up
-- Voice channels get audiences too: a call's media keys come from the MLS
-- group of everyone who can see the channel (docs/e2ee-design.md §9).
-- Categories still have none.
ALTER TABLE server_channels DROP CONSTRAINT server_channels_audience_check;
ALTER TABLE server_channels ADD CONSTRAINT server_channels_audience_check CHECK (kind IN ('text', 'voice') OR audience_id IS NULL);

-- +goose Down
UPDATE server_channels SET audience_id = NULL WHERE kind = 'voice';
ALTER TABLE server_channels DROP CONSTRAINT server_channels_audience_check;
ALTER TABLE server_channels ADD CONSTRAINT server_channels_audience_check CHECK (kind = 'text' OR audience_id IS NULL);
