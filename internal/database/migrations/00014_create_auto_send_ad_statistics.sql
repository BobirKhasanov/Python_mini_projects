-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS auto_send_ad_statistics (
    id SERIAL PRIMARY KEY,
    ads_sent BIGINT NOT NULL DEFAULT 0,
    ads_sent_today BIGINT NOT NULL DEFAULT 0,
    ads_sent_week BIGINT NOT NULL DEFAULT 0,
    ads_sent_month BIGINT NOT NULL DEFAULT 0,
    ads_failed BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    UNIQUE(id)
);

-- Insert initial row with id=1
INSERT INTO auto_send_ad_statistics (id, ads_sent, ads_sent_today, ads_sent_week, ads_sent_month, ads_failed)
VALUES (1, 0, 0, 0, 0, 0)
ON CONFLICT (id) DO NOTHING;

-- Create function to update updated_at timestamp
CREATE OR REPLACE FUNCTION update_auto_send_ad_statistics_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- Create trigger to auto-update updated_at
CREATE TRIGGER auto_send_ad_statistics_updated_at
    BEFORE UPDATE ON auto_send_ad_statistics
    FOR EACH ROW
    EXECUTE FUNCTION update_auto_send_ad_statistics_updated_at();
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TRIGGER IF EXISTS auto_send_ad_statistics_updated_at ON auto_send_ad_statistics;
DROP FUNCTION IF EXISTS update_auto_send_ad_statistics_updated_at();
DROP TABLE IF EXISTS auto_send_ad_statistics;
-- +goose StatementEnd
