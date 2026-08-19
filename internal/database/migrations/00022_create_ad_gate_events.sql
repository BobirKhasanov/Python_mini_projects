-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS ad_gate_events (
    id BIGSERIAL PRIMARY KEY,
    event_type TEXT NOT NULL CHECK (event_type IN ('watch_click', 'reward')),
    chat_id BIGINT NOT NULL DEFAULT 0,
    token TEXT NOT NULL DEFAULT '',
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_ad_gate_events_type_created
    ON ad_gate_events (event_type, created_at DESC);

-- One watch-click / reward per Mini App token (avoids reload and double-complete).
CREATE UNIQUE INDEX IF NOT EXISTS ad_gate_events_type_token_uidx
    ON ad_gate_events (event_type, token)
    WHERE token <> '';
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS ad_gate_events;
-- +goose StatementEnd
