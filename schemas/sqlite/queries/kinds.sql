-- name: ListKinds :many
SELECT * FROM kinds ORDER BY source = 'user', rowid;

-- name: UpsertPackKind :exec
INSERT INTO kinds (id, label, nature, class, asset_class, catalogue, requires_parent, source, created_at, updated_at)
VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, 'pack', ?8, ?8)
ON CONFLICT (id) DO UPDATE SET label = excluded.label, nature = excluded.nature, class = excluded.class,
  asset_class = excluded.asset_class, catalogue = excluded.catalogue, requires_parent = excluded.requires_parent,
  archived_at = NULL, updated_at = excluded.updated_at
WHERE kinds.source = 'pack';

-- name: InsertUserKind :exec
INSERT INTO kinds (id, label, nature, class, asset_class, created_at, updated_at) VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?6);

-- name: UpdateUserKind :execrows
UPDATE kinds SET label = ?, nature = ?, class = ?, asset_class = ?, updated_at = ? WHERE id = ? AND source = 'user';

-- name: SetKindArchivedAt :execrows
UPDATE kinds SET archived_at = ?, updated_at = ? WHERE id = ?;

-- name: DeleteUserKind :execrows
DELETE FROM kinds WHERE id = ? AND source = 'user';

-- name: CountAccountsOfKind :one
SELECT COUNT(*) FROM accounts WHERE kind = ?;
