-- +goose Up
-- +goose StatementBegin
ALTER TABLE settings
ADD COLUMN IF NOT EXISTS premium_until TIMESTAMP WITH TIME ZONE;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE settings DROP COLUMN IF EXISTS premium_until;
-- +goose StatementEnd
