-- name: RefreshServiceJobInput :execrows
UPDATE service_call_results
SET input = sqlc.arg(input)::jsonb,
    updated_at = sqlc.arg(now)
WHERE idempotency_key = sqlc.arg(idempotency_key)
  AND status = sqlc.arg(leased_status)
  AND lease_token = sqlc.arg(lease_token)
  AND lease_expires_at > sqlc.arg(now);
