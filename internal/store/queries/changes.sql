-- name: InsertChange :one
INSERT INTO changes (kind, entity_id, op, payload, at)
VALUES (?, ?, ?, ?, ?)
RETURNING *;

-- name: ListChangesAfter :many
SELECT * FROM changes WHERE seq > ? ORDER BY seq;

-- name: HeadSeq :one
SELECT seq FROM changes ORDER BY seq DESC LIMIT 1;

-- name: CompactChanges :exec
DELETE FROM changes
WHERE seq NOT IN (SELECT MAX(seq) FROM changes GROUP BY kind, entity_id);
