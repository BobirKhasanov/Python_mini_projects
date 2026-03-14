-- name: InsertPaymentLog :one
INSERT INTO payment_log (chat_id, user_id, type, amount_stars, premium_start, premium_end)
VALUES (@chat_id, @user_id, @type, @amount_stars, @premium_start, @premium_end)
RETURNING id, chat_id, user_id, type, amount_stars, premium_start, premium_end, created_at;

-- name: GetDonationsByMonth :many
SELECT user_id, amount_stars, created_at
FROM payment_log
WHERE type = 'donate'
  AND created_at >= @start_time
  AND created_at < @end_time
ORDER BY created_at DESC;

-- name: GetPremiumByMonth :many
SELECT user_id, amount_stars, premium_start, premium_end, created_at
FROM payment_log
WHERE type = 'premium'
  AND created_at >= @start_time
  AND created_at < @end_time
ORDER BY created_at DESC;
