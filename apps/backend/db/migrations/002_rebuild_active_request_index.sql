-- +goose Up

DROP INDEX IF EXISTS idx_requests_active_updated_at;

CREATE INDEX IF NOT EXISTS idx_requests_active_updated_at
  ON requests(updated_at DESC)
  WHERE status NOT IN ('completed', 'failed', 'cancelled');

-- +goose Down

DROP INDEX IF EXISTS idx_requests_active_updated_at;

CREATE INDEX IF NOT EXISTS idx_requests_active_updated_at
  ON requests(updated_at DESC)
  WHERE status NOT IN ('completed', 'failed');
