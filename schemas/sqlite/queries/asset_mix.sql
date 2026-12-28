-- name: ListAssetMix :many
SELECT m.account_id, m.asset_class, m.share_bp
FROM account_asset_mix m JOIN accounts a ON a.id = m.account_id
WHERE a.profile_id IN (sqlc.slice('profile_ids'))
ORDER BY m.account_id, m.asset_class;

-- name: DeleteAssetMix :exec
DELETE FROM account_asset_mix WHERE account_id = ?;

-- name: InsertAssetMix :exec
INSERT INTO account_asset_mix (account_id, asset_class, share_bp) VALUES (?, ?, ?);
