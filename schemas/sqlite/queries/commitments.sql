-- name: InsertCommitment :exec
INSERT INTO commitments (id, profile_id, name, amount, account_id, due_day, payment, frequency, due_month, due_on, autopay, type, active, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?);

-- name: UpdateCommitment :execrows
UPDATE commitments SET name = ?, amount = ?, account_id = ?, due_day = ?, payment = ?, frequency = ?, due_month = ?, due_on = ?, autopay = ?, type = ?, active = ?, updated_at = ?
WHERE id = ?;

-- name: DeleteCommitment :execrows
DELETE FROM commitments WHERE id = ?;

-- name: GetCommitment :one
SELECT * FROM commitments WHERE id = ?;

-- name: ListCommitmentsByProfiles :many
SELECT * FROM commitments WHERE profile_id IN (sqlc.slice('profile_ids')) ORDER BY type, name, id;
