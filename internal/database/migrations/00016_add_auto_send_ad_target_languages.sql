-- +goose Up
-- +goose StatementBegin
ALTER TABLE auto_send_ads ADD COLUMN IF NOT EXISTS target_languages TEXT NOT NULL DEFAULT '';
-- empty = all; otherwise comma-separated e.g. 'uz,ru,en'
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE auto_send_ads DROP COLUMN IF EXISTS target_languages;
-- +goose StatementEnd
