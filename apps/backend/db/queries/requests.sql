-- name: ListRequests :many
SELECT request_id,
       business_key,
       idempotency_key,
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
ORDER BY updated_at DESC
LIMIT sqlc.arg(limit_rows);

-- name: ListActiveRequests :many
SELECT request_id,
       business_key,
       idempotency_key,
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
WHERE NOT (status = ANY(sqlc.arg(terminal_statuses)::text[]))
ORDER BY updated_at DESC
LIMIT sqlc.arg(limit_rows);

-- name: RequestStatusCounts :one
SELECT COUNT(*) FILTER (WHERE status = sqlc.arg(active_status))::integer AS active,
       COUNT(*) FILTER (WHERE status = ANY(sqlc.arg(terminal_statuses)::text[]))::integer AS completed,
       COUNT(*) FILTER (WHERE status = sqlc.arg(incident_status))::integer AS incident
FROM requests;

-- name: RequestWorkflowCommitSummaries :many
SELECT workflow_commit_hash,
       COALESCE(MAX(NULLIF(workflow_short_commit_hash, '')), '')::text AS workflow_short_commit_hash,
       COALESCE(MAX(NULLIF(workflow_source_ref, '')), '')::text AS workflow_source_ref,
       MAX(updated_at)::timestamptz AS latest_request_at,
       COUNT(*) FILTER (WHERE NOT (status = ANY(sqlc.arg(terminal_statuses)::text[])))::integer AS active_requests,
       COUNT(*) FILTER (WHERE status = ANY(sqlc.arg(terminal_statuses)::text[]))::integer AS completed_requests,
       COUNT(*) FILTER (WHERE status = sqlc.arg(incident_status) OR (incident IS NOT NULL AND incident <> 'null'::jsonb))::integer AS incident_requests,
       COUNT(*)::integer AS total_requests
FROM requests
GROUP BY workflow_commit_hash
ORDER BY MAX(updated_at) DESC;

-- name: SearchRequests :many
SELECT request_id,
       business_key,
       idempotency_key,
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
WHERE (sqlc.arg(workflow_id)::text = '' OR workflow_name = sqlc.arg(workflow_id)::text)
  AND (
    sqlc.arg(tab)::text NOT IN (sqlc.arg(active_tab)::text, sqlc.arg(incidents_tab)::text, sqlc.arg(history_tab)::text)
    OR (sqlc.arg(tab)::text = sqlc.arg(active_tab)::text AND NOT (requests.status = ANY(sqlc.arg(terminal_statuses)::text[])))
    OR (sqlc.arg(tab)::text = sqlc.arg(incidents_tab)::text AND (requests.status = sqlc.arg(incident_status) OR (incident IS NOT NULL AND incident <> 'null'::jsonb)))
    OR (sqlc.arg(tab)::text = sqlc.arg(history_tab)::text AND requests.status = ANY(sqlc.arg(terminal_statuses)::text[]))
  )
  AND (
    sqlc.arg(request_search)::text = ''
    OR lower(request_id) LIKE '%' || sqlc.arg(request_search)::text || '%'
    OR lower(business_key) LIKE '%' || sqlc.arg(request_search)::text || '%'
    OR lower(status) LIKE '%' || sqlc.arg(request_search)::text || '%'
    OR lower(context::text) LIKE '%' || sqlc.arg(request_search)::text || '%'
  )
  AND (
    sqlc.arg(execution_search)::text = ''
    OR lower(executions::text) LIKE '%' || sqlc.arg(execution_search)::text || '%'
    OR lower(blocks::text) LIKE '%' || sqlc.arg(execution_search)::text || '%'
    OR EXISTS (
      SELECT 1
      FROM workflow_executions e
      WHERE e.request_id = requests.request_id
        AND (
          lower(e.execution_id) LIKE '%' || sqlc.arg(execution_search)::text || '%'
          OR lower(e.block_id) LIKE '%' || sqlc.arg(execution_search)::text || '%'
          OR lower(e.status) LIKE '%' || sqlc.arg(execution_search)::text || '%'
          OR lower(COALESCE(e.waiting_topic, '')) LIKE '%' || sqlc.arg(execution_search)::text || '%'
        )
    )
  )
ORDER BY created_at DESC
LIMIT sqlc.arg(limit_rows)
OFFSET sqlc.arg(offset_rows);

-- name: CountSearchRequests :one
SELECT COUNT(*)::integer
FROM requests
WHERE (sqlc.arg(workflow_id)::text = '' OR workflow_name = sqlc.arg(workflow_id)::text)
  AND (
    sqlc.arg(tab)::text NOT IN (sqlc.arg(active_tab)::text, sqlc.arg(incidents_tab)::text, sqlc.arg(history_tab)::text)
    OR (sqlc.arg(tab)::text = sqlc.arg(active_tab)::text AND NOT (requests.status = ANY(sqlc.arg(terminal_statuses)::text[])))
    OR (sqlc.arg(tab)::text = sqlc.arg(incidents_tab)::text AND (requests.status = sqlc.arg(incident_status) OR (incident IS NOT NULL AND incident <> 'null'::jsonb)))
    OR (sqlc.arg(tab)::text = sqlc.arg(history_tab)::text AND requests.status = ANY(sqlc.arg(terminal_statuses)::text[]))
  )
  AND (
    sqlc.arg(request_search)::text = ''
    OR lower(request_id) LIKE '%' || sqlc.arg(request_search)::text || '%'
    OR lower(business_key) LIKE '%' || sqlc.arg(request_search)::text || '%'
    OR lower(status) LIKE '%' || sqlc.arg(request_search)::text || '%'
    OR lower(context::text) LIKE '%' || sqlc.arg(request_search)::text || '%'
  )
  AND (
    sqlc.arg(execution_search)::text = ''
    OR lower(executions::text) LIKE '%' || sqlc.arg(execution_search)::text || '%'
    OR lower(blocks::text) LIKE '%' || sqlc.arg(execution_search)::text || '%'
    OR EXISTS (
      SELECT 1
      FROM workflow_executions e
      WHERE e.request_id = requests.request_id
        AND (
          lower(e.execution_id) LIKE '%' || sqlc.arg(execution_search)::text || '%'
          OR lower(e.block_id) LIKE '%' || sqlc.arg(execution_search)::text || '%'
          OR lower(e.status) LIKE '%' || sqlc.arg(execution_search)::text || '%'
          OR lower(COALESCE(e.waiting_topic, '')) LIKE '%' || sqlc.arg(execution_search)::text || '%'
        )
    )
  );

-- name: GetRequest :one
SELECT request_id,
       business_key,
       idempotency_key,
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

-- name: GetRequestByIdempotencyKey :one
SELECT request_id,
       business_key,
       idempotency_key,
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
WHERE workflow_name = sqlc.arg(workflow_name)
  AND idempotency_key = sqlc.arg(idempotency_key);

-- name: CreateRequest :exec
INSERT INTO requests (
  request_id,
  business_key,
  idempotency_key,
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
  sqlc.arg(business_key),
  sqlc.arg(idempotency_key),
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
    business_key = sqlc.arg(business_key),
    idempotency_key = sqlc.arg(idempotency_key),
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
