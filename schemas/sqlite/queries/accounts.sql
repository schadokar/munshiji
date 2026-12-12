-- name: InsertAccount :exec
INSERT INTO accounts (id, profile_id, name, kind, nature, class, currency, tag_id, credit_limit, parent_account_id, catalogue_item_id, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: InsertLoanDetails :exec
INSERT INTO loan_details (account_id, principal, tenure_months, start_on, emi, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: InsertLoanRate :exec
INSERT INTO loan_rates (account_id, effective_from, annual_rate_ppm, created_at) VALUES (?, ?, ?, ?);

-- name: GetAccount :one
SELECT * FROM accounts WHERE id = ?;

-- name: ListAccounts :many
SELECT a.*, COALESCE(t.name, '') AS tag_name
FROM accounts a LEFT JOIN tags t ON t.id = a.tag_id
WHERE a.profile_id IN (sqlc.slice('profile_ids')) AND (a.archived_at IS NULL OR ? = 1)  -- include archived; plain ? because sqlc's ?2 breaks with sqlc.slice
ORDER BY a.name, a.id;

-- name: UpdateAccount :execrows
UPDATE accounts SET name = ?, tag_id = ?, credit_limit = ?, catalogue_item_id = ?, updated_at = ? WHERE id = ?;

-- name: SetAccountArchivedAt :execrows
UPDATE accounts SET archived_at = ?, updated_at = ? WHERE id = ?;

-- name: CountActiveChildren :one
SELECT count(*) FROM accounts WHERE parent_account_id = ? AND archived_at IS NULL;
