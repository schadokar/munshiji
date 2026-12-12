-- name: ListTags :many
SELECT * FROM tags WHERE archived_at IS NULL OR sqlc.arg(include_archived) = 1 ORDER BY name;

-- name: InsertTag :exec
INSERT INTO tags (id, name, created_at, updated_at) VALUES (?, ?, ?, ?);

-- name: RenameTag :execrows
UPDATE tags SET name = ?, updated_at = ? WHERE id = ?;

-- name: SetTagArchivedAt :execrows
UPDATE tags SET archived_at = ?, updated_at = ? WHERE id = ?;

-- name: GetTag :one
SELECT * FROM tags WHERE id = ?;
