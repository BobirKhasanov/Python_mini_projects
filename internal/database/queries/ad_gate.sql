-- name: GetAdGateSettings :one
SELECT id, enabled, mode, free_downloads, updated_at
FROM ad_gate_settings
WHERE id = 1;

-- name: UpdateAdGateSettings :exec
UPDATE ad_gate_settings
SET enabled = $1,
    mode = $2,
    free_downloads = $3,
    updated_at = NOW()
WHERE id = 1;

-- name: SetAdGateEnabled :exec
UPDATE ad_gate_settings
SET enabled = $1,
    updated_at = NOW()
WHERE id = 1;

-- name: SetAdGateMode :exec
UPDATE ad_gate_settings
SET mode = $1,
    updated_at = NOW()
WHERE id = 1;

-- name: SetAdGateFreeDownloads :exec
UPDATE ad_gate_settings
SET free_downloads = $1,
    updated_at = NOW()
WHERE id = 1;

-- name: GetAdGateUser :one
SELECT chat_id, last_ad_watched_at, ad_credits, downloads_since_ad, updated_at, last_reset_date
FROM ad_gate_user
WHERE chat_id = $1;

-- name: UpsertAdGateUserWatched :exec
INSERT INTO ad_gate_user (chat_id, last_ad_watched_at, ad_credits, updated_at)
VALUES ($1, NOW(), 1, NOW())
ON CONFLICT (chat_id) DO UPDATE SET
    last_ad_watched_at = NOW(),
    ad_credits = ad_gate_user.ad_credits + 1,
    updated_at = NOW();

-- name: ConsumeAdGateCredit :exec
UPDATE ad_gate_user
SET ad_credits = GREATEST(ad_credits - 1, 0),
    updated_at = NOW()
WHERE chat_id = $1
  AND ad_credits > 0;

-- name: IncrementDownloadsSinceAd :exec
INSERT INTO ad_gate_user (chat_id, downloads_since_ad, updated_at)
VALUES ($1, 1, NOW())
ON CONFLICT (chat_id) DO UPDATE SET
    downloads_since_ad = ad_gate_user.downloads_since_ad + 1,
    updated_at = NOW();

-- name: ResetDownloadsSinceAd :exec
INSERT INTO ad_gate_user (chat_id, downloads_since_ad, updated_at)
VALUES ($1, 0, NOW())
ON CONFLICT (chat_id) DO UPDATE SET
    downloads_since_ad = 0,
    updated_at = NOW();

-- name: CountAdGateDownloads24h :one
SELECT COUNT(*)::bigint AS count
FROM ad_gate_downloads
WHERE chat_id = $1
  AND created_at > NOW() - INTERVAL '24 hours';

-- name: InsertAdGateDownload :exec
INSERT INTO ad_gate_downloads (chat_id)
VALUES ($1);

-- name: CleanupAdGateDownloads :exec
DELETE FROM ad_gate_downloads
WHERE created_at < NOW() - INTERVAL '48 hours';

-- name: UpsertAdGatePending :exec
INSERT INTO ad_gate_pending (chat_id, url, token, source_message_id, gate_message_id)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (chat_id) DO UPDATE SET
    url = EXCLUDED.url,
    token = EXCLUDED.token,
    source_message_id = EXCLUDED.source_message_id,
    gate_message_id = EXCLUDED.gate_message_id,
    created_at = NOW();

-- name: GetAdGatePendingByToken :one
SELECT chat_id, url, token, source_message_id, gate_message_id, created_at
FROM ad_gate_pending
WHERE token = $1
  AND created_at > NOW() - INTERVAL '30 minutes';

-- name: GetAdGatePendingByChat :one
SELECT chat_id, url, token, source_message_id, gate_message_id, created_at
FROM ad_gate_pending
WHERE chat_id = $1
  AND created_at > NOW() - INTERVAL '30 minutes';

-- name: DeleteAdGatePending :exec
DELETE FROM ad_gate_pending
WHERE chat_id = $1;

-- name: InsertAdGateEvent :exec
INSERT INTO ad_gate_events (event_type, chat_id, token)
VALUES ($1, $2, $3)
ON CONFLICT DO NOTHING;

-- name: CountAdGateEventsSince :one
SELECT
    COALESCE(COUNT(*) FILTER (WHERE event_type = 'watch_click'), 0)::bigint AS watch_clicks,
    COALESCE(COUNT(*) FILTER (WHERE event_type = 'reward'), 0)::bigint AS rewards
FROM ad_gate_events
WHERE created_at >= $1;

-- name: ResetAdGateUserDaily :exec
UPDATE ad_gate_user
SET downloads_since_ad = 0,
    ad_credits = 0,
    last_ad_watched_at = NULL,
    last_reset_date = $2,
    updated_at = NOW()
WHERE chat_id = $1;
