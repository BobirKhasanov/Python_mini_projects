-- +goose Up
-- +goose StatementBegin
ALTER TABLE music_statistics 
ADD COLUMN IF NOT EXISTS caption_button_presses BIGINT NOT NULL DEFAULT 0;
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
ALTER TABLE music_statistics 
DROP COLUMN IF EXISTS caption_button_presses;
-- +goose StatementEnd
