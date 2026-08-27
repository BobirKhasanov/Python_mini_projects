-- +goose Up
-- +goose StatementBegin
ALTER TABLE ad_gate_user
ADD COLUMN IF NOT EXISTS last_reset_date DATE;

-- Initialize last_reset_date to current date for existing users
UPDATE ad_gate_user
SET last_reset_date = CURRENT_DATE
WHERE last_reset_date IS NULL;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE ad_gate_user DROP COLUMN IF EXISTS last_reset_date;
-- +goose StatementEnd
