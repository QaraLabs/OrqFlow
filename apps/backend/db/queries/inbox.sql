-- name: StoreInboxMessage :execrows
INSERT INTO message_inbox (
  workflow_id, message_id, request_id, business_key, topic, payload, received_at, expires_at
) VALUES (
  sqlc.arg(workflow_id), sqlc.arg(message_id), sqlc.arg(request_id), sqlc.arg(business_key), sqlc.arg(topic),
  sqlc.arg(payload)::jsonb, sqlc.arg(received_at), sqlc.arg(expires_at)
)
ON CONFLICT (message_id) DO NOTHING;

-- name: FindPendingInboxMessage :one
SELECT message_id, request_id, business_key, topic, payload, received_at, expires_at
FROM message_inbox
WHERE consumed_at IS NULL
  AND expires_at > sqlc.arg(now)
  AND topic = sqlc.arg(topic)
  AND workflow_id = sqlc.arg(workflow_id)
  AND ((sqlc.arg(request_id)::text <> '' AND request_id = sqlc.arg(request_id))
    OR (sqlc.arg(business_key)::text <> '' AND business_key = sqlc.arg(business_key)))
ORDER BY received_at, message_id
LIMIT 1;

-- name: ConsumeInboxMessage :execrows
UPDATE message_inbox
SET consumed_at = sqlc.arg(now),
    consumed_request_id = sqlc.arg(consumed_request_id),
    consumed_execution_id = sqlc.arg(consumed_execution_id)
WHERE message_id = sqlc.arg(message_id)
  AND consumed_at IS NULL
  AND expires_at > sqlc.arg(now);

-- name: DeleteExpiredInboxMessages :exec
DELETE FROM message_inbox
WHERE expires_at <= sqlc.arg(now);

-- name: WakeInboxExecutions :exec
UPDATE workflow_executions AS execution
SET status = sqlc.arg(ready_status),
    run_at = sqlc.arg(now),
    lease_owner = NULL,
    lease_expires_at = NULL,
    updated_at = sqlc.arg(now)
FROM requests AS request
WHERE request.request_id = execution.request_id
  AND execution.status = sqlc.arg(waiting_status)
  AND execution.waiting_topic = sqlc.arg(topic)
  AND request.workflow_name = sqlc.arg(workflow_id)
  AND ((sqlc.arg(request_id)::text <> '' AND request.request_id = sqlc.arg(request_id))
    OR (sqlc.arg(business_key)::text <> '' AND request.business_key = sqlc.arg(business_key)));

-- name: WakeExecutionsWithPendingInbox :exec
UPDATE workflow_executions AS execution
SET status = sqlc.arg(ready_status),
    run_at = sqlc.arg(now),
    lease_owner = NULL,
    lease_expires_at = NULL,
    updated_at = sqlc.arg(now)
FROM message_inbox AS inbox, requests AS request
WHERE request.request_id = execution.request_id
  AND inbox.topic = execution.waiting_topic
  AND inbox.workflow_id = request.workflow_name
  AND inbox.consumed_at IS NULL
  AND inbox.expires_at > sqlc.arg(now)
  AND execution.status = sqlc.arg(waiting_status)
  AND ((inbox.request_id <> '' AND inbox.request_id = request.request_id)
    OR (inbox.business_key <> '' AND inbox.business_key = request.business_key))
  AND request.request_id = sqlc.arg(request_id);

-- name: GetInboxMessage :one
SELECT workflow_id, message_id, request_id, business_key, topic, payload, received_at, expires_at,
       consumed_at, consumed_request_id, consumed_execution_id
FROM message_inbox
WHERE message_id = sqlc.arg(message_id);
