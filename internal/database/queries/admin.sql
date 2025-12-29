-- name: GetAllChats :many
SELECT chat_id, type, created_at 
FROM chat 
ORDER BY created_at DESC;

-- name: GetUserStats :one
WITH user_downloads AS (
    SELECT 
        COUNT(*) as total_downloads,
        COALESCE(SUM(mf.file_size), 0) as total_size
    FROM media m
    JOIN media_item mi ON mi.media_id = m.id
    JOIN media_format mf ON mf.item_id = mi.id
    WHERE m.content_id LIKE '%' || @user_id::text || '%'
        OR EXISTS (
            SELECT 1 FROM chat c 
            WHERE c.chat_id = @user_id 
            AND c.type = 'private'
        )
),
user_chat AS (
    SELECT chat_id, type, created_at, updated_at
    FROM chat
    WHERE chat_id = @user_id
)
SELECT 
    COALESCE((SELECT chat_id FROM user_chat), 0)::BIGINT as chat_id,
    COALESCE((SELECT type FROM user_chat), 'private')::chat_type as chat_type,
    COALESCE((SELECT created_at FROM user_chat), NOW())::TIMESTAMP WITH TIME ZONE as first_seen,
    COALESCE((SELECT updated_at FROM user_chat), NOW())::TIMESTAMP WITH TIME ZONE as last_seen,
    COALESCE((SELECT total_downloads FROM user_downloads), 0)::BIGINT as total_downloads,
    COALESCE((SELECT total_size FROM user_downloads), 0)::BIGINT as total_downloads_size;

