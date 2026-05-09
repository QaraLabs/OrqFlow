-- name: CreateWorkflowSnapshot :exec
INSERT INTO workflow_snapshots (
  commit_hash,
  short_commit_hash,
  source_ref,
  source_graph_hash,
  source_graph,
  revision,
  lifecycle,
  definition,
  source_contract,
  validation,
  published_at,
  contract_updated_at
) VALUES (
  sqlc.arg(commit_hash),
  sqlc.arg(short_commit_hash),
  sqlc.arg(source_ref),
  sqlc.arg(source_graph_hash),
  sqlc.arg(source_graph)::jsonb,
  sqlc.arg(revision),
  sqlc.arg(lifecycle),
  sqlc.arg(definition)::jsonb,
  sqlc.arg(source_contract),
  sqlc.arg(validation)::jsonb,
  sqlc.arg(published_at),
  sqlc.arg(contract_updated_at)
);

-- name: UpsertWorkflowRuntime :exec
INSERT INTO workflow_runtime (
  name,
  active_commit_hash,
  watcher
) VALUES (
  'default',
  sqlc.arg(active_commit_hash),
  sqlc.arg(watcher)::jsonb
)
ON CONFLICT (name) DO UPDATE
SET active_commit_hash = EXCLUDED.active_commit_hash,
    watcher = EXCLUDED.watcher;

-- name: GetWorkflowSnapshot :one
SELECT commit_hash,
       short_commit_hash,
       source_ref,
       source_graph_hash,
       source_graph,
       revision,
       lifecycle,
       definition,
       source_contract,
       validation,
       published_at,
       contract_updated_at
FROM workflow_snapshots
WHERE commit_hash = sqlc.arg(commit_hash);

-- name: LatestSnapshotRevision :one
SELECT COALESCE(MAX(revision), 0)::integer
FROM workflow_snapshots
WHERE source_graph_hash = sqlc.arg(source_graph_hash);

-- name: ActiveCommitHash :one
SELECT active_commit_hash
FROM workflow_runtime
WHERE name = 'default';

-- name: WatcherStatus :one
SELECT watcher
FROM workflow_runtime
WHERE name = 'default';
