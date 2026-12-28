-- name: GetCatalogueVersion :one
SELECT catalogue_version FROM household WHERE id = 'household';

-- name: SetCatalogueVersion :execrows
UPDATE household SET catalogue_version = ?, updated_at = ? WHERE id = 'household';

-- name: UpsertCatalogueItem :exec
INSERT INTO catalogue_items (id, market, type, code, isin, name, name_lc, extra, scheme_type, category, active, version, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, 1, ?, ?, ?)
ON CONFLICT (id) DO UPDATE SET
  isin = excluded.isin, name = excluded.name, name_lc = excluded.name_lc, extra = excluded.extra,
  scheme_type = excluded.scheme_type, category = excluded.category,
  active = 1, version = excluded.version, updated_at = excluded.updated_at;

-- name: DeactivateStaleCatalogue :exec
UPDATE catalogue_items SET active = 0, updated_at = ?
WHERE market = ? AND version != ? AND active = 1 AND source = 'pack';

-- name: GetCatalogueItem :one
SELECT id, market, type, code, isin, name, extra, scheme_type, category, active FROM catalogue_items WHERE id = ?;

-- name: InsertUserCatalogueItem :execrows
INSERT INTO catalogue_items (id, market, type, code, name, name_lc, active, version, source, created_at, updated_at)
SELECT sqlc.arg(id), sqlc.arg(market), sqlc.arg(type), sqlc.arg(code), sqlc.arg(name), sqlc.arg(name_lc), 1, 'user', 'user', sqlc.arg(ts), sqlc.arg(ts)
WHERE NOT EXISTS (SELECT 1 FROM catalogue_items WHERE market = sqlc.arg(market) AND type = sqlc.arg(type) AND name_lc = sqlc.arg(name_lc) AND active = 1);
