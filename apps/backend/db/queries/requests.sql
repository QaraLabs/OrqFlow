-- name: ListRequests :many
SELECT request_id,
       workflow_name,
       workflow_snapshot_id,
       workflow_commit_hash,
       workflow_short_commit_hash,
       workflow_source_ref,
       status,
       context,
       blocks,
       executions,
       incident,
       metadata,
       revision,
       created_at,
       updated_at
FROM requests
ORDER BY updated_at DESC;

-- name: ListActiveRequests :many
SELECT request_id,
       workflow_name,
       workflow_snapshot_id,
       workflow_commit_hash,
       workflow_short_commit_hash,
       workflow_source_ref,
       status,
       context,
       blocks,
       executions,
       incident,
       metadata,
       revision,
       created_at,
       updated_at
FROM requests
WHERE status NOT IN ('completed', 'failed')
ORDER BY updated_at DESC;

-- name: GetRequest :one
SELECT request_id,
       workflow_name,
       workflow_snapshot_id,
       workflow_commit_hash,
       workflow_short_commit_hash,
       workflow_source_ref,
       status,
       context,
       blocks,
       executions,
       incident,
       metadata,
       revision,
       created_at,
       updated_at
FROM requests
WHERE request_id = sqlc.arg(request_id);

-- name: CreateRequest :exec
INSERT INTO requests (
  request_id,
  workflow_name,
  workflow_snapshot_id,
  workflow_commit_hash,
  workflow_short_commit_hash,
  workflow_source_ref,
  status,
  context,
  blocks,
  executions,
  incident,
  metadata,
  revision,
  created_at,
  updated_at
) VALUES (
  sqlc.arg(request_id),
  sqlc.arg(workflow_name),
  sqlc.arg(workflow_snapshot_id),
  sqlc.arg(workflow_commit_hash),
  sqlc.arg(workflow_short_commit_hash),
  sqlc.arg(workflow_source_ref),
  sqlc.arg(status),
  sqlc.arg(request_context)::jsonb,
  sqlc.arg(blocks)::jsonb,
  sqlc.arg(executions)::jsonb,
  sqlc.arg(incident)::jsonb,
  sqlc.arg(metadata)::jsonb,
  sqlc.arg(revision),
  sqlc.arg(created_at),
  sqlc.arg(updated_at)
);

-- name: UpdateRequest :execrows
UPDATE requests
SET workflow_name = sqlc.arg(workflow_name),
    workflow_snapshot_id = sqlc.arg(workflow_snapshot_id),
    workflow_commit_hash = sqlc.arg(workflow_commit_hash),
    workflow_short_commit_hash = sqlc.arg(workflow_short_commit_hash),
    workflow_source_ref = sqlc.arg(workflow_source_ref),
    status = sqlc.arg(status),
    context = sqlc.arg(request_context)::jsonb,
    blocks = sqlc.arg(blocks)::jsonb,
    executions = sqlc.arg(executions)::jsonb,
    incident = sqlc.arg(incident)::jsonb,
    metadata = sqlc.arg(metadata)::jsonb,
    revision = sqlc.arg(revision),
    updated_at = sqlc.arg(updated_at)
WHERE request_id = sqlc.arg(request_id)
  AND revision = sqlc.arg(expected_revision);
