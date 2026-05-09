-- name: EnsureSchemaMigrations :exec
CREATE TABLE IF NOT EXISTS schema_migrations (
  version BIGINT PRIMARY KEY,
  name TEXT NOT NULL,
  applied_at TIMESTAMP NOT NULL DEFAULT NOW()
);

-- name: ListAppliedMigrations :many
SELECT version
FROM schema_migrations
ORDER BY version;

-- name: RecordMigration :exec
INSERT INTO schema_migrations (
  version,
  name
) VALUES (
  sqlc.arg(version),
  sqlc.arg(name)
);
