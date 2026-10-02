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
      WHEN EXCLUDED.status = ANY(sqlc.arg(clear_lease_statuses)::text[]) THEN NULL
      ELSE workflow_executions.lease_owner
    END,
    lease_expires_at = CASE
      WHEN EXCLUDED.status = ANY(sqlc.arg(clear_lease_statuses)::text[]) THEN NULL
      ELSE workflow_executions.lease_expires_at
    END,
    idempotency_key = EXCLUDED.idempotency_key,
    updated_at = EXCLUDED.updated_at;

-- name: ClaimReadyWorkflowExecutions :many
WITH picked AS (
  SELECT execution_id
  FROM workflow_executions
  WHERE (
      workflow_executions.status = sqlc.arg(ready_status)
      AND run_at <= sqlc.arg(now)
    )
    OR (
      workflow_executions.status = sqlc.arg(leased_status)
      AND lease_expires_at < sqlc.arg(now)
    )
  ORDER BY run_at ASC, created_at ASC
  LIMIT sqlc.arg(limit_rows)
  FOR UPDATE SKIP LOCKED
)
UPDATE workflow_executions AS e
SET status = sqlc.arg(leased_status),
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

-- name: FindWaitingExecutions :many
SELECT execution.execution_id,
       execution.request_id,
       execution.workflow_snapshot_id,
       execution.block_id,
       execution.status,
       execution.run_at,
       execution.waiting_topic,
       execution.lease_owner,
       execution.lease_expires_at,
       execution.attempt,
       execution.idempotency_key,
       execution.created_at,
       execution.updated_at
FROM workflow_executions AS execution
JOIN requests AS request ON request.request_id = execution.request_id
WHERE execution.status = ANY(sqlc.arg(waiting_statuses)::text[])
  AND execution.waiting_topic = sqlc.arg(topic)
  AND (sqlc.arg(request_id)::text = '' OR request.request_id = sqlc.arg(request_id))
  AND (sqlc.arg(business_key)::text = '' OR request.business_key = sqlc.arg(business_key))
ORDER BY execution.created_at
LIMIT 2;

-- name: MarkRequestWorkflowExecutionsTerminal :exec
UPDATE workflow_executions
SET status = sqlc.arg(status),
    lease_owner = NULL,
    lease_expires_at = NULL,
    updated_at = sqlc.arg(updated_at)
WHERE request_id = sqlc.arg(request_id)
  AND status = ANY(sqlc.arg(live_statuses)::text[]);

-- name: CancelMissingRequestWorkflowExecutions :exec
UPDATE workflow_executions
SET status = sqlc.arg(cancelled_status),
    lease_owner = NULL,
    lease_expires_at = NULL,
    updated_at = sqlc.arg(updated_at)
WHERE request_id = sqlc.arg(request_id)
  AND status = ANY(sqlc.arg(live_statuses)::text[])
  AND NOT (execution_id = ANY(sqlc.arg(active_execution_ids)::text[]));

-- name: CancelRequestServiceJobs :exec
UPDATE service_call_results
SET status = sqlc.arg(cancelled_status),
    worker_id = NULL,
    lease_token = NULL,
    lease_expires_at = NULL,
    updated_at = sqlc.arg(updated_at)
WHERE request_id = sqlc.arg(request_id)
  AND status = ANY(sqlc.arg(live_statuses)::text[]);

-- name: CancelServiceJobsForCancelledExecutions :exec
UPDATE service_call_results AS job
SET status = sqlc.arg(cancelled_status),
    worker_id = NULL,
    lease_token = NULL,
    lease_expires_at = NULL,
    updated_at = sqlc.arg(updated_at)
FROM workflow_executions AS execution
WHERE job.execution_id = execution.execution_id
  AND execution.request_id = sqlc.arg(request_id)
  AND execution.status = sqlc.arg(cancelled_execution_status)
  AND job.status = ANY(sqlc.arg(live_statuses)::text[]);

-- name: UpsertServiceCallResult :one
INSERT INTO service_call_results (
  idempotency_key,
  request_id,
  execution_id,
  block_id,
  topic,
  input,
  status,
  response,
  error,
  error_code,
  available_at,
  created_at,
  updated_at
) VALUES (
  sqlc.arg(idempotency_key),
  sqlc.arg(request_id),
  sqlc.arg(execution_id),
  sqlc.arg(block_id),
  sqlc.arg(topic),
  sqlc.arg(input)::jsonb,
  sqlc.arg(status),
  sqlc.arg(response)::jsonb,
  sqlc.narg(error),
  sqlc.narg(error_code),
  sqlc.arg(available_at),
  sqlc.arg(created_at),
  sqlc.arg(updated_at)
)
ON CONFLICT (idempotency_key) DO UPDATE
SET idempotency_key = service_call_results.idempotency_key
RETURNING idempotency_key,
          request_id,
          execution_id,
          block_id,
          topic,
          input,
          status,
          response,
          error,
          error_code,
          available_at,
          created_at,
          updated_at,
          (xmax = 0) AS inserted;

-- name: CompleteServiceCallResult :exec
UPDATE service_call_results
SET status = sqlc.arg(status),
    response = sqlc.arg(response)::jsonb,
    error = sqlc.narg(error),
    error_code = NULL,
    updated_at = sqlc.arg(updated_at)
WHERE idempotency_key = sqlc.arg(idempotency_key);

-- name: ActivateServiceJobs :many
WITH picked AS (
  SELECT job.idempotency_key
  FROM service_call_results AS job
  JOIN workflow_executions AS execution ON execution.execution_id = job.execution_id
  WHERE job.topic = ANY(sqlc.arg(topics)::text[])
    AND job.available_at <= sqlc.arg(now)
    AND execution.status = sqlc.arg(waiting_execution_status)
    AND (
      job.status = sqlc.arg(available_status)
      OR (job.status = sqlc.arg(leased_status) AND job.lease_expires_at < sqlc.arg(now))
    )
  ORDER BY job.available_at, job.created_at
  LIMIT sqlc.arg(limit_rows)
  FOR UPDATE SKIP LOCKED
)
UPDATE service_call_results AS job
SET status = sqlc.arg(leased_status),
    worker_id = sqlc.arg(worker_id),
    lease_token = sqlc.arg(lease_token),
    lease_expires_at = sqlc.arg(lease_expires_at),
    attempt = job.attempt + 1,
    updated_at = sqlc.arg(now)
FROM picked
WHERE job.idempotency_key = picked.idempotency_key
RETURNING job.idempotency_key,
          job.request_id,
          job.execution_id,
          job.block_id,
          job.topic,
          job.input,
          job.status,
          job.response,
          job.error,
          job.error_code,
          job.worker_id,
          job.lease_token,
          job.lease_expires_at,
          job.attempt,
          job.available_at,
          job.created_at,
          job.updated_at;

-- name: CompleteServiceJob :one
WITH completed AS (
  UPDATE service_call_results AS job
  SET status = sqlc.arg(completed_status),
      response = sqlc.arg(response)::jsonb,
      error = NULL,
      error_code = NULL,
      updated_at = sqlc.arg(now)
  WHERE job.idempotency_key = sqlc.arg(idempotency_key)
    AND job.status = sqlc.arg(leased_status)
    AND job.lease_token = sqlc.arg(lease_token)
  RETURNING *
), wake AS (
  UPDATE workflow_executions AS execution
  SET status = sqlc.arg(ready_status),
      run_at = sqlc.arg(now),
      lease_owner = NULL,
      lease_expires_at = NULL,
      updated_at = sqlc.arg(now)
  FROM completed
  WHERE execution.execution_id = completed.execution_id
    AND execution.status = sqlc.arg(waiting_status)
  RETURNING execution.execution_id
)
SELECT completed.*
FROM completed
WHERE EXISTS (SELECT 1 FROM wake);

-- name: FailServiceJob :one
WITH failed AS (
  UPDATE service_call_results AS job
  SET status = sqlc.arg(failed_status),
      response = '{}'::jsonb,
      error = sqlc.arg(error),
      error_code = sqlc.narg(error_code),
      updated_at = sqlc.arg(now)
  WHERE job.idempotency_key = sqlc.arg(idempotency_key)
    AND job.status = sqlc.arg(leased_status)
    AND job.lease_token = sqlc.arg(lease_token)
  RETURNING *
), wake AS (
  UPDATE workflow_executions AS execution
  SET status = sqlc.arg(ready_status),
      run_at = sqlc.arg(now),
      lease_owner = NULL,
      lease_expires_at = NULL,
      updated_at = sqlc.arg(now)
  FROM failed
  WHERE execution.execution_id = failed.execution_id
    AND execution.status = sqlc.arg(waiting_status)
  RETURNING execution.execution_id
)
SELECT failed.*
FROM failed
WHERE EXISTS (SELECT 1 FROM wake);

-- name: ExtendServiceJob :one
UPDATE service_call_results
SET lease_expires_at = sqlc.arg(lease_expires_at),
    updated_at = sqlc.arg(now)
WHERE idempotency_key = sqlc.arg(idempotency_key)
  AND status = sqlc.arg(leased_status)
  AND lease_token = sqlc.arg(lease_token)
RETURNING *;

-- name: ReleaseServiceJob :one
UPDATE service_call_results
SET status = sqlc.arg(available_status),
    worker_id = NULL,
    lease_token = NULL,
    lease_expires_at = NULL,
    available_at = sqlc.arg(now),
    updated_at = sqlc.arg(now)
WHERE idempotency_key = sqlc.arg(idempotency_key)
  AND status = sqlc.arg(leased_status)
  AND lease_token = sqlc.arg(lease_token)
RETURNING *;

-- name: RetryServiceJob :exec
UPDATE service_call_results
SET status = sqlc.arg(available_status),
    worker_id = NULL,
    lease_token = NULL,
    lease_expires_at = NULL,
    error_code = NULL,
    available_at = sqlc.arg(available_at),
    updated_at = sqlc.arg(now)
WHERE idempotency_key = sqlc.arg(idempotency_key)
  AND status = sqlc.arg(failed_status);

-- name: ResetServiceJob :exec
UPDATE service_call_results
SET status = sqlc.arg(available_status),
    response = '{}'::jsonb,
    error = NULL,
    error_code = NULL,
    worker_id = NULL,
    lease_token = NULL,
    lease_expires_at = NULL,
    attempt = 0,
    available_at = sqlc.arg(now),
    updated_at = sqlc.arg(now)
WHERE idempotency_key = sqlc.arg(idempotency_key);

-- name: ListServiceJobs :many
SELECT *
FROM service_call_results
ORDER BY updated_at DESC
LIMIT sqlc.arg(limit_rows);

-- name: GetServiceJob :one
SELECT *
FROM service_call_results
WHERE idempotency_key = sqlc.arg(idempotency_key);
