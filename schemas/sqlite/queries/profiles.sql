-- name: ListProfiles :many
SELECT * FROM profiles WHERE archived_at IS NULL OR sqlc.arg(include_archived) = 1 ORDER BY id; -- ULIDs: creation order

-- name: GetProfile :one
SELECT * FROM profiles WHERE id = ?;

-- name: InsertProfile :exec
INSERT INTO profiles (id, name, created_at, updated_at) VALUES (?, ?, ?, ?);

-- name: RenameProfile :execrows
UPDATE profiles SET name = ?, updated_at = ? WHERE id = ?;

-- name: SetProfileInHousehold :execrows
UPDATE profiles SET in_household = ?, updated_at = ? WHERE id = ?;

-- name: SetProfileArchivedAt :execrows
UPDATE profiles SET archived_at = ?, updated_at = ? WHERE id = ?;
