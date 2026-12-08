-- name: ListCategories :many
SELECT * FROM categories
WHERE (archived_at IS NULL OR sqlc.arg(include_archived) = 1) AND (type = sqlc.arg(type) OR sqlc.arg(type) = '')
ORDER BY type, name;

-- name: RenameCategory :execrows
UPDATE categories SET name = ?, updated_at = ? WHERE id = ?;

-- name: SetCategoryArchivedAt :execrows
UPDATE categories SET archived_at = ?, updated_at = ? WHERE id = ?;
