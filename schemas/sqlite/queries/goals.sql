-- name: InsertGoal :exec
INSERT INTO goals (id, name, target_amount, target_on, milestone_amount, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?);

-- name: UpdateGoal :execrows
UPDATE goals SET name = ?, target_amount = ?, target_on = ?, milestone_amount = ?, updated_at = ? WHERE id = ?;

-- name: SetGoalArchivedAt :execrows
UPDATE goals SET archived_at = ?, updated_at = ? WHERE id = ?;

-- name: GetGoal :one
SELECT id, name, target_amount, target_on, milestone_amount, archived_at FROM goals WHERE id = ?;

-- name: InsertGoalMember :exec
INSERT INTO goal_members (goal_id, profile_id) VALUES (?, ?);

-- name: ListGoalMembers :many
SELECT profile_id FROM goal_members WHERE goal_id = ? ORDER BY rowid;

-- name: DeleteGoalMembers :exec
DELETE FROM goal_members WHERE goal_id = ?;

-- name: DeleteGoalMember :execrows
DELETE FROM goal_members WHERE goal_id = ? AND profile_id = ?;

-- name: InsertGoalAllocation :exec
INSERT INTO goal_allocations (goal_id, account_id, share_bp) VALUES (?, ?, ?);

-- name: ListGoalAllocations :many
SELECT account_id, share_bp FROM goal_allocations WHERE goal_id = ? ORDER BY rowid;

-- name: DeleteGoalAllocations :exec
DELETE FROM goal_allocations WHERE goal_id = ?;

-- name: DeleteMemberAllocations :exec
DELETE FROM goal_allocations WHERE goal_id = ? AND account_id IN (SELECT id FROM accounts WHERE profile_id = ?);

-- name: SumOtherActiveShares :one
SELECT CAST(COALESCE(SUM(a.share_bp), 0) AS INTEGER) FROM goal_allocations a JOIN goals g ON g.id = a.goal_id
WHERE a.account_id = ? AND g.archived_at IS NULL AND g.id != ?;

-- name: ListGoalIDsByProfiles :many
SELECT DISTINCT g.id, g.name FROM goals g JOIN goal_members m ON m.goal_id = g.id
WHERE m.profile_id IN (sqlc.slice('profile_ids')) AND (g.archived_at IS NULL OR ? = 1)  -- include archived; plain ? because sqlc's ?2 breaks with sqlc.slice
ORDER BY g.name, g.id;
