-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS ad_gate_settings (
    id INTEGER PRIMARY KEY CHECK (id = 1),
    enabled BOOLEAN NOT NULL DEFAULT false,
    mode TEXT NOT NULL DEFAULT 'once_per_day' CHECK (mode IN ('once_per_day', 'after_n')),
    free_downloads INTEGER NOT NULL DEFAULT 3 CHECK (free_downloads >= 0 AND free_downloads <= 1000),
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

INSERT INTO ad_gate_settings (id, enabled, mode, free_downloads)
VALUES (1, false, 'once_per_day', 3)
ON CONFLICT (id) DO NOTHING;

CREATE TABLE IF NOT EXISTS ad_gate_user (
    chat_id BIGINT PRIMARY KEY,
    last_ad_watched_at TIMESTAMP WITH TIME ZONE,
    ad_credits INTEGER NOT NULL DEFAULT 0,
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS ad_gate_downloads (
    id BIGSERIAL PRIMARY KEY,
    chat_id BIGINT NOT NULL,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_ad_gate_downloads_chat_created
    ON ad_gate_downloads (chat_id, created_at DESC);

CREATE TABLE IF NOT EXISTS ad_gate_pending (
    chat_id BIGINT PRIMARY KEY,
    url TEXT NOT NULL,
    token TEXT NOT NULL UNIQUE,
    source_message_id BIGINT NOT NULL DEFAULT 0,
    gate_message_id BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS ad_gate_pending;
DROP TABLE IF EXISTS ad_gate_downloads;
DROP TABLE IF EXISTS ad_gate_user;
DROP TABLE IF EXISTS ad_gate_settings;
-- +goose StatementEnd
