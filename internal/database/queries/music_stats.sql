-- name: IncrementAnalyzeSongPresses :exec
UPDATE music_statistics 
SET analyze_song_presses = analyze_song_presses + 1 
WHERE id = 1;

-- name: IncrementSongRecognitionSuccess :exec
UPDATE music_statistics 
SET song_recognition_success = song_recognition_success + 1 
WHERE id = 1;

-- name: IncrementSongRecognitionFailed :exec
UPDATE music_statistics 
SET song_recognition_failed = song_recognition_failed + 1 
WHERE id = 1;

-- name: IncrementSongsDownloaded :exec
UPDATE music_statistics 
SET songs_downloaded = songs_downloaded + 1 
WHERE id = 1;

-- name: IncrementCaptionButtonPresses :exec
UPDATE music_statistics 
SET caption_button_presses = caption_button_presses + 1 
WHERE id = 1;

-- name: ResetMusicStatistics :exec
UPDATE music_statistics 
SET 
    analyze_song_presses = 0,
    song_recognition_success = 0,
    song_recognition_failed = 0,
    songs_downloaded = 0,
    caption_button_presses = 0,
    updated_at = NOW()
WHERE id = 1;

-- name: GetMusicStatistics :one
SELECT 
    analyze_song_presses,
    song_recognition_success,
    song_recognition_failed,
    songs_downloaded,
    caption_button_presses,
    updated_at
FROM music_statistics
WHERE id = 1;
