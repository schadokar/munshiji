-- name: GetCatalogueVersion :one
SELECT catalogue_version FROM household WHERE id = 'household';

-- name: SetCatalogueVersion :execrows
UPDATE household SET catalogue_version = ?, updated_at = ? WHERE id = 'household';

-- name: UpsertCatalogueItem :exec
INSERT INTO catalogue_items (id, market, type, code, isin, name, name_lc, extra, active, version, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET
  isin = excluded.isin, name = excluded.name, name_lc = excluded.name_lc, extra = excluded.extra,
  active = 1, version = excluded.version, updated_at = excluded.updated_at;

-- name: DeactivateStaleCatalogue :exec
UPDATE catalogue_items SET active = 0, updated_at = ?
WHERE market = ? AND version != ? AND active = 1;

-- name: GetCatalogueItem :one
SELECT id, market, type, code, isin, name, extra, active FROM catalogue_items WHERE id = ?;
