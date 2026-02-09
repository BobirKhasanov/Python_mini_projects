-- name: GetAutoSendAd :one
SELECT 
    id,
    text_content,
    media_type,
    media_file_id,
    caption,
    buttons,
    is_active,
    created_at,
    updated_at
FROM auto_send_ads
WHERE id = 1;

-- name: UpdateAutoSendAd :exec
UPDATE auto_send_ads
SET 
    text_content = $1,
    media_type = $2,
    media_file_id = $3,
    caption = $4,
    buttons = $5,
    is_active = $6,
    updated_at = NOW()
WHERE id = 1;

-- name: SetAutoSendAdActive :exec
UPDATE auto_send_ads
SET 
    is_active = $1,
    updated_at = NOW()
WHERE id = 1;

-- name: DeleteAutoSendAd :exec
UPDATE auto_send_ads
SET 
    text_content = NULL,
    media_type = 'none',
    media_file_id = NULL,
    caption = NULL,
    buttons = NULL,
    is_active = false,
    updated_at = NOW()
WHERE id = 1;
