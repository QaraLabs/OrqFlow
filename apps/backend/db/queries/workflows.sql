-- name: CreateWorkflowSnapshot :execrows
INSERT INTO workflow_snapshots (
  snapshot_id,
  workflow_id,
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
  sqlc.arg(snapshot_id),
  sqlc.arg(workflow_id),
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
)
ON CONFLICT (snapshot_id) DO NOTHING;

-- name: UpsertActiveWorkflow :exec
INSERT INTO active_workflows (
  workflow_id,
  active_snapshot_id,
  updated_at
) VALUES (
  sqlc.arg(workflow_id),
  sqlc.arg(active_snapshot_id),
  sqlc.arg(updated_at)
)
ON CONFLICT (workflow_id) DO UPDATE
SET active_snapshot_id = EXCLUDED.active_snapshot_id,
    updated_at = EXCLUDED.updated_at;

-- name: CreateWorkflowDeployment :exec
INSERT INTO workflow_deployments (
  deployment_id,
  workflow_id,
  status,
  snapshot_id,
  source,
  ci,
  actor,
  commit_hash,
  workflow_path,
  snapshot_commit_hash,
  created_at
) VALUES (
  sqlc.arg(deployment_id),
  sqlc.arg(workflow_id),
  sqlc.arg(status),
  sqlc.arg(snapshot_id),
  sqlc.arg(source)::jsonb,
  sqlc.arg(ci)::jsonb,
  sqlc.arg(actor),
  sqlc.arg(commit_hash),
  sqlc.arg(workflow_path),
  sqlc.arg(snapshot_commit_hash),
  sqlc.arg(created_at)
);

-- name: ListWorkflowDeployments :many
SELECT deployment_id,
       workflow_id,
       status,
       snapshot_id,
       source,
       ci,
       actor,
       commit_hash,
       workflow_path,
       snapshot_commit_hash,
       created_at
FROM workflow_deployments
ORDER BY created_at DESC
LIMIT sqlc.arg(limit_count);

-- name: GetWorkflowSnapshot :one
SELECT snapshot_id,
       workflow_id,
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
FROM workflow_snapshots
WHERE snapshot_id = sqlc.arg(snapshot_id);

-- name: GetWorkflowSnapshotByCommitHash :one
SELECT snapshot_id,
       workflow_id,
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
FROM workflow_snapshots
WHERE commit_hash = sqlc.arg(commit_hash)
ORDER BY published_at DESC
LIMIT 1;

-- name: LatestSnapshotRevision :one
SELECT COALESCE(MAX(revision), 0)::integer
FROM workflow_snapshots
WHERE source_graph_hash = sqlc.arg(source_graph_hash);

-- name: ListActiveWorkflows :many
SELECT snapshot.snapshot_id,
       snapshot.workflow_id,
       snapshot.commit_hash,
       snapshot.short_commit_hash,
       snapshot.source_ref,
       snapshot.source_graph_hash,
       snapshot.source_graph,
       snapshot.revision,
       snapshot.lifecycle,
       snapshot.definition,
       snapshot.source_contract,
       snapshot.validation,
       snapshot.published_at,
       snapshot.contract_updated_at
FROM active_workflows AS active
JOIN workflow_snapshots AS snapshot ON snapshot.snapshot_id = active.active_snapshot_id
  AND snapshot.workflow_id = active.workflow_id
ORDER BY snapshot.workflow_id;

-- name: ActiveWorkflow :one
SELECT snapshot.snapshot_id,
       snapshot.workflow_id,
       snapshot.commit_hash,
       snapshot.short_commit_hash,
       snapshot.source_ref,
       snapshot.source_graph_hash,
       snapshot.source_graph,
       snapshot.revision,
       snapshot.lifecycle,
       snapshot.definition,
       snapshot.source_contract,
       snapshot.validation,
       snapshot.published_at,
       snapshot.contract_updated_at
FROM active_workflows AS active
JOIN workflow_snapshots AS snapshot ON snapshot.snapshot_id = active.active_snapshot_id
  AND snapshot.workflow_id = active.workflow_id
WHERE active.workflow_id = sqlc.arg(workflow_id);
