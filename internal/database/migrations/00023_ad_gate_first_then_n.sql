-- +goose Up
-- +goose StatementBegin
ALTER TABLE ad_gate_settings DROP CONSTRAINT IF EXISTS ad_gate_settings_mode_check;
ALTER TABLE ad_gate_settings ADD CONSTRAINT ad_gate_settings_mode_check
    CHECK (mode IN ('once_per_day', 'after_n', 'first_then_n'));
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
UPDATE ad_gate_settings SET mode = 'after_n' WHERE mode = 'first_then_n';
ALTER TABLE ad_gate_settings DROP CONSTRAINT IF EXISTS ad_gate_settings_mode_check;
ALTER TABLE ad_gate_settings ADD CONSTRAINT ad_gate_settings_mode_check
    CHECK (mode IN ('once_per_day', 'after_n'));
-- +goose StatementEnd
