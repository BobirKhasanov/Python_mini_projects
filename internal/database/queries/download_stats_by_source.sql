-- name: GetDownloadStatsBySource :many
SELECT
    m.extractor_id,
    COUNT(*) AS total_downloads
FROM media m
JOIN media_item mi ON mi.media_id = m.id
JOIN media_format mf ON mf.item_id = mi.id
WHERE m.created_at >= @since_date::TIMESTAMP WITH TIME ZONE
GROUP BY m.extractor_id
ORDER BY total_downloads DESC;

