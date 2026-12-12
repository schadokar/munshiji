-- name: InsertCheckin :exec
INSERT INTO checkins (id, profile_id, checked_on, note, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?);

-- name: GetCheckin :one
SELECT id, profile_id, checked_on, note, created_at FROM checkins WHERE id = ?;

-- name: DeleteCheckin :execrows
DELETE FROM checkins WHERE id = ?;

-- name: ListCheckinsByProfiles :many
-- Plain ? for from/to: sqlc's numbered args (?2) break when sqlc.slice expands.
SELECT id, profile_id, checked_on, note FROM checkins
WHERE profile_id IN (sqlc.slice('profile_ids'))
  AND checked_on >= ? AND checked_on <= ?  -- from, to
ORDER BY checked_on, id;

-- name: PreviousCheckin :one
SELECT id, profile_id, checked_on, note FROM checkins
WHERE profile_id = ? AND checked_on < ? AND id != ?
ORDER BY checked_on DESC LIMIT 1;

-- name: InsertBalance :exec
INSERT INTO checkin_balances (checkin_id, account_id, balance, invested) VALUES (?, ?, ?, ?);
-- name: ListBalances :many
SELECT account_id, balance, invested FROM checkin_balances WHERE checkin_id = ? ORDER BY account_id;

-- name: InsertIncome :exec
INSERT INTO checkin_income (checkin_id, category_id, amount) VALUES (?, ?, ?);
-- name: ListIncome :many
SELECT category_id, amount FROM checkin_income WHERE checkin_id = ? ORDER BY category_id;

-- name: InsertContribution :exec
INSERT INTO checkin_contributions (checkin_id, account_id, amount) VALUES (?, ?, ?);
-- name: ListContributions :many
SELECT account_id, amount FROM checkin_contributions WHERE checkin_id = ? ORDER BY account_id;

-- name: InsertFxRate :exec
INSERT INTO checkin_fx_rates (checkin_id, currency, rate_micros) VALUES (?, ?, ?);
-- name: ListFxRates :many
SELECT currency, rate_micros FROM checkin_fx_rates WHERE checkin_id = ? ORDER BY currency;

-- name: InsertTransaction :exec
INSERT INTO transactions (id, checkin_id, from_account_id, to_account_id, from_amount, to_amount, category_id, note, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?);
-- name: ListTransactions :many
SELECT id, from_account_id, to_account_id, from_amount, to_amount, category_id, note FROM transactions WHERE checkin_id = ? ORDER BY created_at, id;
