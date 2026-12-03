-- name: InsertWorkspace :one
INSERT INTO workspaces (id, project_id, name, slug, branch, base_branch, path, status, origin_machine_id, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: ListActiveWorkspaces :many
SELECT * FROM workspaces WHERE deleted_at IS NULL ORDER BY created_at, id;

-- name: GetWorkspace :one
SELECT * FROM workspaces WHERE id = ?;

-- name: SetWorkspaceStatus :one
UPDATE workspaces
SET status = ?, error = ?, updated_at = ?, version = version + 1
WHERE id = ? AND deleted_at IS NULL
RETURNING *;

-- name: ReplaceWorkspaceStatus :many
UPDATE workspaces
SET status = sqlc.arg(new_status), error = sqlc.arg(error), updated_at = sqlc.arg(updated_at), version = version + 1
WHERE status = sqlc.arg(old_status) AND deleted_at IS NULL
RETURNING *;

-- name: SoftDeleteWorkspace :one
UPDATE workspaces
SET deleted_at = ?, updated_at = ?, version = version + 1
WHERE id = ? AND deleted_at IS NULL
RETURNING *;

-- name: CountActiveWorkspaces :one
SELECT COUNT(*) FROM workspaces WHERE project_id = ? AND deleted_at IS NULL;
