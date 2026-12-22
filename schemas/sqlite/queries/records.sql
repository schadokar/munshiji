-- name: InsertAccountEntry :exec
INSERT INTO account_entries (id, account_id, on_date, type, amount, quantity, unit_price, note, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: ListAccountEntries :many
SELECT id, account_id, on_date, type, amount, quantity, unit_price, note FROM account_entries
WHERE account_id = ? ORDER BY on_date, id;

-- name: DeleteAccountEntry :execrows
DELETE FROM account_entries WHERE id = ? AND account_id = ?;

-- name: DeleteAccountEntriesByType :exec
DELETE FROM account_entries WHERE account_id = ? AND type = ?;
