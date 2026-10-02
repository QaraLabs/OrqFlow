-- name: CreateRequestEvent :exec
INSERT INTO request_events (
  event_id,
  request_id,
  execution_id,
  type,
  message,
  payload,
  correlation_id,
  occurred_at
) VALUES (
  sqlc.arg(event_id),
  sqlc.arg(request_id),
  sqlc.arg(execution_id),
  sqlc.arg(type),
  sqlc.arg(message),
  sqlc.arg(payload)::jsonb,
  sqlc.arg(correlation_id),
  sqlc.arg(occurred_at)
);

-- name: ListEvents :many
SELECT event_id,
       request_id,
       execution_id,
       type,
       message,
       payload,
       correlation_id,
       occurred_at
FROM request_events
WHERE request_id = sqlc.arg(request_id)
ORDER BY occurred_at DESC
LIMIT sqlc.arg(limit_rows);

-- name: ListRecentEvents :many
SELECT event_id,
       request_id,
       execution_id,
       type,
       message,
       payload,
       correlation_id,
       occurred_at
FROM request_events
ORDER BY occurred_at DESC
LIMIT sqlc.arg(limit_rows);

-- name: CountRequestEvents :one
SELECT COUNT(*)::bigint FROM request_events WHERE request_id = sqlc.arg(request_id);

-- name: ListRequestEventsPage :many
SELECT event_id, request_id, execution_id, type, message, payload, correlation_id, occurred_at
FROM request_events
WHERE request_id = sqlc.arg(request_id)
ORDER BY occurred_at DESC, event_id DESC
LIMIT sqlc.arg(limit_rows) OFFSET sqlc.arg(offset_rows);
