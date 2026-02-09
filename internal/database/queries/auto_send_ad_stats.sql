-- name: GetAutoSendAdStatistics :one
SELECT
    ads_sent,
    ads_sent_today,
    ads_sent_week,
    ads_sent_month,
    ads_failed,
    updated_at
FROM auto_send_ad_statistics
WHERE id = 1;

-- name: IncrementAutoSendAdSent :exec
UPDATE auto_send_ad_statistics
SET
    ads_sent = ads_sent + 1,
    ads_sent_today = ads_sent_today + 1,
    ads_sent_week = ads_sent_week + 1,
    ads_sent_month = ads_sent_month + 1,
    updated_at = NOW()
WHERE id = 1;

-- name: IncrementAutoSendAdFailed :exec
UPDATE auto_send_ad_statistics
SET
    ads_failed = ads_failed + 1,
    updated_at = NOW()
WHERE id = 1;

-- name: ResetAutoSendAdStatisticsDaily :exec
UPDATE auto_send_ad_statistics
SET
    ads_sent_today = 0,
    updated_at = NOW()
WHERE id = 1;

-- name: ResetAutoSendAdStatisticsWeekly :exec
UPDATE auto_send_ad_statistics
SET
    ads_sent_week = 0,
    updated_at = NOW()
WHERE id = 1;

-- name: ResetAutoSendAdStatisticsMonthly :exec
UPDATE auto_send_ad_statistics
SET
    ads_sent_month = 0,
    updated_at = NOW()
WHERE id = 1;
