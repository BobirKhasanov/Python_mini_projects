-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS auto_send_ads (
    id SERIAL PRIMARY KEY,
    text_content TEXT,
    media_type VARCHAR(20) CHECK (media_type IN ('none', 'photo', 'video')),
    media_file_id VARCHAR(255),
    caption TEXT,
    buttons JSONB,
    is_active BOOLEAN NOT NULL DEFAULT false,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    UNIQUE(id)
);

-- Insert initial row with id=1 (only one active ad at a time)
-- Use DO NOTHING to avoid errors if row already exists
INSERT INTO auto_send_ads (id, is_active)
VALUES (1, false)
ON CONFLICT (id) DO NOTHING;

-- Ensure the sequence is set correctly (in case id=1 was inserted manually)
SELECT setval('auto_send_ads_id_seq', GREATEST(1, (SELECT COALESCE(MAX(id), 0) FROM auto_send_ads)));

-- Create function to update updated_at timestamp
CREATE OR REPLACE FUNCTION update_auto_send_ads_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- Create trigger to auto-update updated_at
CREATE TRIGGER auto_send_ads_updated_at
    BEFORE UPDATE ON auto_send_ads
    FOR EACH ROW
    EXECUTE FUNCTION update_auto_send_ads_updated_at();
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TRIGGER IF EXISTS auto_send_ads_updated_at ON auto_send_ads;
DROP FUNCTION IF EXISTS update_auto_send_ads_updated_at();
DROP TABLE IF EXISTS auto_send_ads;
-- +goose StatementEnd
