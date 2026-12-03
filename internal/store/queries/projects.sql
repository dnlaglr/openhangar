-- name: InsertProject :one
INSERT INTO projects (id, name, path, origin_machine_id, created_at, updated_at)
VALUES (?, ?, ?, ?, ?, ?)
RETURNING *;

-- name: ListActiveProjects :many
SELECT * FROM projects WHERE deleted_at IS NULL ORDER BY created_at, id;

-- name: GetProject :one
SELECT * FROM projects WHERE id = ?;

-- name: SoftDeleteProject :one
UPDATE projects
SET deleted_at = ?, updated_at = ?, version = version + 1
WHERE id = ? AND deleted_at IS NULL
RETURNING *;

-- name: CountOlderActiveProjectsNamed :one
SELECT COUNT(*) FROM projects WHERE name = ? AND id < ? AND deleted_at IS NULL;
