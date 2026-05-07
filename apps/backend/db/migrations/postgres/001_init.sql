-- +goose Up
CREATE TABLE IF NOT EXISTS requests (
  request_id TEXT PRIMARY KEY,
  workflow_name TEXT NOT NULL,
  workflow_version TEXT NOT NULL,
  status TEXT NOT NULL,
  context JSONB NOT NULL,
  blocks JSONB NOT NULL,
  executions JSONB NOT NULL,
  incident JSONB,
  metadata JSONB NOT NULL,
  revision BIGINT NOT NULL,
  created_at TIMESTAMP NOT NULL,
  updated_at TIMESTAMP NOT NULL
);

CREATE TABLE IF NOT EXISTS request_events (
  event_id TEXT PRIMARY KEY,
  request_id TEXT NOT NULL,
  execution_id TEXT,
  type TEXT NOT NULL,
  message TEXT NOT NULL,
  payload JSONB NOT NULL,
  correlation_id TEXT,
  occurred_at TIMESTAMP NOT NULL
);

CREATE TABLE IF NOT EXISTS workflow_versions (
  version TEXT PRIMARY KEY,
  source_version TEXT NOT NULL,
  revision INTEGER NOT NULL,
  lifecycle TEXT NOT NULL,
  definition JSONB NOT NULL,
  source_contract TEXT NOT NULL,
  validation JSONB NOT NULL,
  published_at TIMESTAMP NOT NULL,
  contract_version TEXT NOT NULL,
  contract_updated_at TIMESTAMP NOT NULL
);

CREATE TABLE IF NOT EXISTS workflow_runtime (
  name TEXT PRIMARY KEY,
  active_version TEXT NOT NULL,
  watcher JSONB NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_requests_status_updated_at ON requests(status, updated_at);
CREATE INDEX IF NOT EXISTS idx_requests_workflow_version ON requests(workflow_version, status);
CREATE INDEX IF NOT EXISTS idx_request_events_request_id_occurred_at ON request_events(request_id, occurred_at);

-- +goose Down
DROP INDEX IF EXISTS idx_request_events_request_id_occurred_at;
DROP INDEX IF EXISTS idx_requests_workflow_version;
DROP INDEX IF EXISTS idx_requests_status_updated_at;
DROP TABLE IF EXISTS workflow_runtime;
DROP TABLE IF EXISTS workflow_versions;
DROP TABLE IF EXISTS request_events;
DROP TABLE IF EXISTS requests;
