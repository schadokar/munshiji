-- name: InsertHousehold :exec
INSERT INTO household (id, market, base_currency, created_at, updated_at) VALUES ('household', ?, ?, ?, ?);

-- name: InsertLogin :exec
INSERT INTO logins (id, username, password_hash, is_owner, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?);

-- name: InsertCategory :exec
INSERT INTO categories (id, name, type, created_at, updated_at) VALUES (?, ?, ?, ?, ?);

-- name: GetLoginByUsername :one
SELECT * FROM logins WHERE username = ?;

-- name: GetLoginByID :one
SELECT * FROM logins WHERE id = ?;

-- name: UpdatePasswordHash :execrows
UPDATE logins SET password_hash = ?, updated_at = ? WHERE id = ?;

-- name: DeleteLogin :execrows
DELETE FROM logins WHERE id = ?;

-- name: InsertSession :exec
INSERT INTO sessions (token_hash, login_id, last_seen_at, created_at) VALUES (?, ?, ?, ?);

-- name: GetSession :one
SELECT * FROM sessions WHERE token_hash = ?;

-- name: TouchSession :exec
UPDATE sessions SET last_seen_at = ? WHERE token_hash = ?;

-- name: DeleteSession :exec
DELETE FROM sessions WHERE token_hash = ?;

-- name: DeleteSessionsExcept :exec
DELETE FROM sessions WHERE login_id = ? AND token_hash != ?;

-- name: ListKindsInUse :many
SELECT DISTINCT kind FROM accounts;

-- name: DeleteAllSessions :exec
DELETE FROM sessions;

-- name: CountSessions :one
SELECT count(*) FROM sessions WHERE login_id = ?;

-- name: ListLoginsWithLastSeen :many
SELECT l.id, l.username, l.is_owner, l.created_at, CAST(COALESCE(MAX(s.last_seen_at), '') AS TEXT) AS last_seen
FROM logins l LEFT JOIN sessions s ON s.login_id = l.id
GROUP BY l.id ORDER BY l.is_owner DESC, l.username;
