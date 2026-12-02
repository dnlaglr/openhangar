-- name: GetMachineID :one
SELECT id FROM machine LIMIT 1;

-- name: InsertMachine :exec
INSERT INTO machine (id, created_at) VALUES (?, ?);
