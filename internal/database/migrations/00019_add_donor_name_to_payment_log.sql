-- +goose Up
-- +goose StatementBegin
ALTER TABLE payment_log ADD COLUMN IF NOT EXISTS donor_name TEXT;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE payment_log DROP COLUMN IF EXISTS donor_name;
-- +goose StatementEnd
