-- +goose Up
-- +goose StatementBegin
-- Short-lived pending entries for "Add to playlist" (keyed by short id from callback_data)
CREATE TABLE IF NOT EXISTS playlist_pending (
    id TEXT PRIMARY KEY,
    file_id TEXT NOT NULL,
    title TEXT NOT NULL DEFAULT '',
    artist TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

-- User's saved playlist items (we re-send audio by file_id)
CREATE TABLE IF NOT EXISTS user_playlist (
    id SERIAL PRIMARY KEY,
    user_id BIGINT NOT NULL,
    file_id TEXT NOT NULL,
    title TEXT NOT NULL DEFAULT '',
    artist TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_user_playlist_user_id ON user_playlist (user_id);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP INDEX IF EXISTS idx_user_playlist_user_id;
DROP TABLE IF EXISTS user_playlist;
DROP TABLE IF EXISTS playlist_pending;
-- +goose StatementEnd
