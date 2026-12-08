-- name: CountHouseholds :one
SELECT count(*) FROM household;

-- name: SetBackupSettings :execrows
UPDATE household SET backup_dir = ?, backup_keep = ?, updated_at = ? WHERE id = 'household';
