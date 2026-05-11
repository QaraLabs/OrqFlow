-- name: UpsertWorkflowExecution :exec
INSERT INTO workflow_executions (
  execution_id,
  request_id,
  workflow_snapshot_id,
  block_id,
  status,
  run_at,
  waiting_topic,
  lease_owner,
  lease_expires_at,
  attempt,
  idempotency_key,
  created_at,
  updated_at
) VALUES (
  sqlc.arg(execution_id),
  sqlc.arg(request_id),
  sqlc.arg(workflow_snapshot_id),
  sqlc.arg(block_id),
  sqlc.arg(status),
  sqlc.arg(run_at),
  sqlc.narg(waiting_topic),
  sqlc.narg(lease_owner),
  sqlc.narg(lease_expires_at),
  sqlc.arg(attempt),
  sqlc.arg(idempotency_key),
  sqlc.arg(created_at),
  sqlc.arg(updated_at)
)
ON CONFLICT (execution_id) DO UPDATE
SET request_id = EXCLUDED.request_id,
    workflow_snapshot_id = EXCLUDED.workflow_snapshot_id,
    block_id = EXCLUDED.block_id,
    status = EXCLUDED.status,
    run_at = EXCLUDED.run_at,
    waiting_topic = EXCLUDED.waiting_topic,
    lease_owner = CASE
      WHEN EXCLUDED.status IN ('ready', 'waiting', 'completed', 'cancelled', 'incident') THEN NULL
      ELSE workflow_executions.lease_owner
    END,
    lease_expires_at = CASE
      WHEN EXCLUDED.status IN ('ready', 'waiting', 'completed', 'cancelled', 'incident') THEN NULL
      ELSE workflow_executions.lease_expires_at
    END,
    idempotency_key = EXCLUDED.idempotency_key,
    updated_at = EXCLUDED.updated_at;

-- name: ClaimReadyWorkflowExecutions :many
WITH picked AS (
  SELECT execution_id
  FROM workflow_executions
  WHERE (
      status = 'ready'
      AND run_at <= sqlc.arg(now)
    )
    OR (
      status = 'leased'
      AND lease_expires_at < sqlc.arg(now)
    )
  ORDER BY run_at ASC, created_at ASC
  LIMIT sqlc.arg(limit_rows)
  FOR UPDATE SKIP LOCKED
)
UPDATE workflow_executions AS e
SET status = 'leased',
    lease_owner = sqlc.arg(lease_owner),
    lease_expires_at = sqlc.arg(lease_expires_at),
    attempt = e.attempt + 1,
    updated_at = sqlc.arg(now)
FROM picked
WHERE e.execution_id = picked.execution_id
RETURNING e.execution_id,
          e.request_id,
          e.workflow_snapshot_id,
          e.block_id,
          e.status,
          e.run_at,
          e.waiting_topic,
          e.lease_owner,
          e.lease_expires_at,
          e.attempt,
          e.idempotency_key,
          e.created_at,
          e.updated_at;

-- name: ListWorkflowExecutionsByRequest :many
SELECT execution_id,
       request_id,
       workflow_snapshot_id,
       block_id,
       status,
       run_at,
       waiting_topic,
       lease_owner,
       lease_expires_at,
       attempt,
       idempotency_key,
       created_at,
       updated_at
FROM workflow_executions
WHERE request_id = sqlc.arg(request_id)
ORDER BY created_at ASC;

-- name: MarkRequestWorkflowExecutionsTerminal :exec
UPDATE workflow_executions
SET status = sqlc.arg(status),
    lease_owner = NULL,
    lease_expires_at = NULL,
    updated_at = sqlc.arg(updated_at)
WHERE request_id = sqlc.arg(request_id)
  AND status IN ('ready', 'leased', 'waiting');

-- name: RuntimeQueueStatusCounts :many
SELECT status,
       COUNT(*)::integer AS count,
       MIN(run_at) AS oldest_run_at,
       MIN(lease_expires_at) AS next_lease_expiry
FROM workflow_executions
WHERE status IN ('ready', 'leased', 'waiting', 'incident')
GROUP BY status
ORDER BY status;

-- name: RuntimeWorkerLeases :many
SELECT lease_owner,
       COUNT(*)::integer AS leased_count,
       MAX(updated_at) AS last_seen_at,
       MIN(lease_expires_at) AS next_lease_expiry
FROM workflow_executions
WHERE status = 'leased'
  AND lease_owner IS NOT NULL
GROUP BY lease_owner
ORDER BY lease_owner;

-- name: UpsertServiceCallResult :one
INSERT INTO service_call_results (
  idempotency_key,
  request_id,
  execution_id,
  block_id,
  status,
  response,
  error,
  created_at,
  updated_at
) VALUES (
  sqlc.arg(idempotency_key),
  sqlc.arg(request_id),
  sqlc.arg(execution_id),
  sqlc.arg(block_id),
  sqlc.arg(status),
  sqlc.arg(response)::jsonb,
  sqlc.narg(error),
  sqlc.arg(created_at),
  sqlc.arg(updated_at)
)
ON CONFLICT (idempotency_key) DO UPDATE
SET idempotency_key = service_call_results.idempotency_key
RETURNING idempotency_key,
          request_id,
          execution_id,
          block_id,
          status,
          response,
          error,
          created_at,
          updated_at,
          (xmax = 0) AS inserted;

-- name: CompleteServiceCallResult :exec
UPDATE service_call_results
SET status = sqlc.arg(status),
    response = sqlc.arg(response)::jsonb,
    error = sqlc.narg(error),
    updated_at = sqlc.arg(updated_at)
WHERE idempotency_key = sqlc.arg(idempotency_key);
