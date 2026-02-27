-- name: InsertPlaylistPending :one
INSERT INTO playlist_pending (id, file_id, title, artist)
VALUES ($1, $2, $3, $4)
RETURNING id;

-- name: GetPlaylistPending :one
SELECT id, file_id, title, artist, created_at
FROM playlist_pending
WHERE id = $1;

-- name: DeletePlaylistPending :exec
DELETE FROM playlist_pending
WHERE id = $1;

-- name: InsertUserPlaylist :one
INSERT INTO user_playlist (user_id, file_id, title, artist)
VALUES ($1, $2, $3, $4)
RETURNING id;

-- name: ListUserPlaylistByUser :many
SELECT id, user_id, file_id, title, artist, created_at
FROM user_playlist
WHERE user_id = $1
ORDER BY created_at DESC;

-- name: DeleteUserPlaylistItem :exec
DELETE FROM user_playlist
WHERE id = $1 AND user_id = $2;

-- name: GetPlaylistStatsByUser :many
SELECT user_id, COUNT(*)::BIGINT AS song_count
FROM user_playlist
GROUP BY user_id
ORDER BY song_count DESC;
