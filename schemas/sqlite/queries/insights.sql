-- name: ListInsightAssumptions :many
SELECT key, value FROM insight_assumptions;

-- name: SetInsightAssumption :exec
UPDATE insight_assumptions SET value = ? WHERE key = ?;

-- name: ListEmergencyAccounts :many
SELECT e.account_id FROM insight_emergency_accounts e JOIN accounts a ON a.id = e.account_id
WHERE a.profile_id IN (sqlc.slice('profile_ids')) AND a.archived_at IS NULL
ORDER BY e.rowid;

-- name: DeleteEmergencyAccounts :exec
DELETE FROM insight_emergency_accounts
WHERE account_id IN (SELECT id FROM accounts WHERE profile_id IN (sqlc.slice('profile_ids')));

-- name: InsertEmergencyAccount :execrows
INSERT INTO insight_emergency_accounts (account_id)
SELECT id FROM accounts
WHERE id = ? AND profile_id IN (sqlc.slice('profile_ids')) AND archived_at IS NULL AND nature = 'asset';
