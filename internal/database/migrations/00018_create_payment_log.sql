-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS payment_log (
    id BIGSERIAL PRIMARY KEY,
    chat_id BIGINT NOT NULL,
    user_id BIGINT NOT NULL,
    type TEXT NOT NULL CHECK (type IN ('donate', 'premium')),
    amount_stars INT NOT NULL,
    premium_start TIMESTAMP WITH TIME ZONE,
    premium_end TIMESTAMP WITH TIME ZONE,
    created_at TIMESTAMP WITH TIME ZONE DEFAULT CURRENT_TIMESTAMP NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_payment_log_created_at ON payment_log (created_at);
CREATE INDEX IF NOT EXISTS idx_payment_log_type ON payment_log (type);
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TABLE IF EXISTS payment_log;
-- +goose StatementEnd
