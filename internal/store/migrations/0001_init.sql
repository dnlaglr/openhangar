CREATE TABLE machine (
  id TEXT PRIMARY KEY,
  created_at INTEGER NOT NULL
) STRICT;

CREATE TABLE projects (
  id TEXT PRIMARY KEY,
  name TEXT NOT NULL,
  path TEXT NOT NULL,
  origin_machine_id TEXT NOT NULL,
  version INTEGER NOT NULL DEFAULT 1,
  created_at INTEGER NOT NULL,
  updated_at INTEGER NOT NULL,
  deleted_at INTEGER
) STRICT;

CREATE UNIQUE INDEX projects_active_path ON projects (path) WHERE deleted_at IS NULL;

CREATE TABLE changes (
  seq INTEGER PRIMARY KEY AUTOINCREMENT,
  kind INTEGER NOT NULL,
  entity_id TEXT NOT NULL,
  op INTEGER NOT NULL,
  payload BLOB,
  at INTEGER NOT NULL
) STRICT;

CREATE INDEX changes_entity ON changes (kind, entity_id);
