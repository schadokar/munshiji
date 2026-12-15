-- name: UpsertTransaction :exec
INSERT INTO transactions (id, profile_id, occurred_on, from_account_id, to_account_id, from_amount, to_amount, category_id, note, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET occurred_on = excluded.occurred_on, from_account_id = excluded.from_account_id, to_account_id = excluded.to_account_id,
  from_amount = excluded.from_amount, to_amount = excluded.to_amount, category_id = excluded.category_id, note = excluded.note, updated_at = excluded.updated_at;

-- name: GetTransaction :one
SELECT id, profile_id, occurred_on, from_account_id, to_account_id, from_amount, to_amount, category_id, note FROM transactions WHERE id = ?;

-- name: DeleteTransaction :execrows
DELETE FROM transactions WHERE id = ?;

-- name: ListTransactionsBetween :many
-- A check-in's period: after the previous check-in's date, up to its own (D-083).
SELECT id, profile_id, occurred_on, from_account_id, to_account_id, from_amount, to_amount, category_id, note FROM transactions
WHERE profile_id = ? AND occurred_on > ? AND occurred_on <= ? ORDER BY occurred_on, created_at, id;

-- name: ListTransactionsAfter :many
-- Pending: after the profile's latest check-in.
SELECT id, profile_id, occurred_on, from_account_id, to_account_id, from_amount, to_amount, category_id, note FROM transactions
WHERE profile_id = ? AND occurred_on > ? ORDER BY occurred_on, created_at, id;

-- name: ListTransactionsByProfiles :many
SELECT id, profile_id, occurred_on, from_account_id, to_account_id, from_amount, to_amount, category_id, note FROM transactions
WHERE profile_id IN (sqlc.slice('profile_ids')) ORDER BY occurred_on, created_at, id;
