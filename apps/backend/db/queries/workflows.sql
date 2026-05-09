-- name: CreateWorkflowVersion :exec
INSERT INTO workflow_versions (
  version,
  source_version,
  revision,
  lifecycle,
  definition,
  source_contract,
  validation,
  published_at,
  contract_version,
  contract_updated_at
) VALUES (
  sqlc.arg(version),
  sqlc.arg(source_version),
  sqlc.arg(revision),
  sqlc.arg(lifecycle),
  sqlc.arg(definition)::jsonb,
  sqlc.arg(source_contract),
  sqlc.arg(validation)::jsonb,
  sqlc.arg(published_at),
  sqlc.arg(contract_version),
  sqlc.arg(contract_updated_at)
);

-- name: UpsertWorkflowRuntime :exec
INSERT INTO workflow_runtime (
  name,
  active_version,
  watcher
) VALUES (
  'default',
  sqlc.arg(active_version),
  sqlc.arg(watcher)::jsonb
)
ON CONFLICT (name) DO UPDATE
SET active_version = EXCLUDED.active_version,
    watcher = EXCLUDED.watcher;

-- name: GetWorkflowVersion :one
SELECT version,
       source_version,
       revision,
       lifecycle,
       definition,
       source_contract,
       validation,
       published_at,
       contract_version,
       contract_updated_at
FROM workflow_versions
WHERE version = sqlc.arg(version);

-- name: LatestRevision :one
SELECT COALESCE(MAX(revision), 0)::integer
FROM workflow_versions
WHERE source_version = sqlc.arg(source_version);

-- name: ActiveVersionID :one
SELECT active_version
FROM workflow_runtime
WHERE name = 'default';

-- name: WatcherStatus :one
SELECT watcher
FROM workflow_runtime
WHERE name = 'default';
