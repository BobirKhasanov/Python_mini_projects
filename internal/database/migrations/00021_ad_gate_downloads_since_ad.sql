-- +goose Up
-- +goose StatementBegin
ALTER TABLE ad_gate_user
ADD COLUMN IF NOT EXISTS downloads_since_ad INTEGER NOT NULL DEFAULT 0;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE ad_gate_user DROP COLUMN IF EXISTS downloads_since_ad;
-- +goose StatementEnd
