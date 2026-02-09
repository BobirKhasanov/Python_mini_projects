-- +goose Up
-- +goose StatementBegin
CREATE TABLE IF NOT EXISTS music_statistics (
    id SERIAL PRIMARY KEY,
    analyze_song_presses BIGINT NOT NULL DEFAULT 0,
    song_recognition_success BIGINT NOT NULL DEFAULT 0,
    song_recognition_failed BIGINT NOT NULL DEFAULT 0,
    songs_downloaded BIGINT NOT NULL DEFAULT 0,
    created_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    updated_at TIMESTAMP WITH TIME ZONE NOT NULL DEFAULT NOW(),
    UNIQUE(id)
);

-- Insert initial row with id=1
INSERT INTO music_statistics (id, analyze_song_presses, song_recognition_success, song_recognition_failed, songs_downloaded)
VALUES (1, 0, 0, 0, 0)
ON CONFLICT (id) DO NOTHING;

-- Create function to update updated_at timestamp
CREATE OR REPLACE FUNCTION update_music_statistics_updated_at()
RETURNS TRIGGER AS $$
BEGIN
    NEW.updated_at = NOW();
    RETURN NEW;
END;
$$ LANGUAGE plpgsql;

-- Create trigger to auto-update updated_at
CREATE TRIGGER music_statistics_updated_at
    BEFORE UPDATE ON music_statistics
    FOR EACH ROW
    EXECUTE FUNCTION update_music_statistics_updated_at();
-- +goose StatementEnd

-- +goose Down
-- +goose StatementBegin
DROP TRIGGER IF EXISTS music_statistics_updated_at ON music_statistics;
DROP FUNCTION IF EXISTS update_music_statistics_updated_at();
DROP TABLE IF EXISTS music_statistics;
-- +goose StatementEnd
