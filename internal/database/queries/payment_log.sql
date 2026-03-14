-- name: InsertPaymentLog :one
INSERT INTO payment_log (chat_id, user_id, type, amount_stars, premium_start, premium_end, donor_name)
VALUES (@chat_id, @user_id, @type, @amount_stars, @premium_start, @premium_end, @donor_name)
RETURNING id, chat_id, user_id, type, amount_stars, premium_start, premium_end, created_at, donor_name;

-- name: GetTopDonators :many
SELECT user_id, COALESCE(MAX(donor_name), '')::text AS donor_name, SUM(amount_stars)::int AS total_stars
FROM payment_log
WHERE type = 'donate'
GROUP BY user_id
ORDER BY total_stars DESC
LIMIT 10;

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
