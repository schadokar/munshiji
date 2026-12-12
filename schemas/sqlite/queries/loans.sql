-- name: GetLoanDetails :one
SELECT principal, tenure_months, start_on, emi FROM loan_details WHERE account_id = ?;

-- name: ListLoanRates :many
SELECT effective_from, annual_rate_ppm FROM loan_rates WHERE account_id = ? ORDER BY effective_from;

-- name: UpdateLoanDetails :execrows
UPDATE loan_details SET principal = ?, tenure_months = ?, start_on = ?, emi = ?, updated_at = ? WHERE account_id = ?;

-- name: ListLoanIDsByProfiles :many
SELECT a.id FROM accounts a JOIN loan_details d ON d.account_id = a.id
WHERE a.profile_id IN (sqlc.slice('profile_ids')) AND a.archived_at IS NULL
ORDER BY a.name, a.id;
