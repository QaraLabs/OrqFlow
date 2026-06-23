-- +goose Up

CREATE TABLE IF NOT EXISTS requests (
  request_id TEXT PRIMARY KEY,
  workflow_name TEXT NOT NULL,
  workflow_snapshot_id TEXT NOT NULL,
  workflow_commit_hash TEXT NOT NULL,
  workflow_short_commit_hash TEXT NOT NULL,
  workflow_source_ref TEXT NOT NULL,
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

CREATE TABLE IF NOT EXISTS workflow_executions (
  execution_id TEXT PRIMARY KEY,
  request_id TEXT NOT NULL,
  workflow_snapshot_id TEXT NOT NULL,
  block_id TEXT NOT NULL,
  status TEXT NOT NULL,
  run_at TIMESTAMPTZ NOT NULL,
  waiting_topic TEXT,
  lease_owner TEXT,
  lease_expires_at TIMESTAMPTZ,
  attempt INTEGER NOT NULL DEFAULT 0,
  idempotency_key TEXT NOT NULL,
  created_at TIMESTAMPTZ NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS service_call_results (
  idempotency_key TEXT PRIMARY KEY,
  request_id TEXT NOT NULL,
  execution_id TEXT NOT NULL,
  block_id TEXT NOT NULL,
  status TEXT NOT NULL,
  response JSONB,
  error TEXT,
  created_at TIMESTAMPTZ NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS workflow_snapshots (
  snapshot_id TEXT PRIMARY KEY,
  commit_hash TEXT NOT NULL,
  short_commit_hash TEXT NOT NULL,
  source_ref TEXT NOT NULL,
  source_graph_hash TEXT NOT NULL,
  source_graph JSONB NOT NULL,
  revision INTEGER NOT NULL,
  lifecycle TEXT NOT NULL,
  definition JSONB NOT NULL,
  source_contract TEXT NOT NULL,
  validation JSONB NOT NULL,
  published_at TIMESTAMP NOT NULL,
  contract_updated_at TIMESTAMP NOT NULL
);

CREATE TABLE IF NOT EXISTS workflow_runtime (
  name TEXT PRIMARY KEY,
  active_snapshot_id TEXT,
  active_commit_hash TEXT,
  status JSONB NOT NULL
);

CREATE TABLE IF NOT EXISTS workflow_deployments (
  deployment_id TEXT PRIMARY KEY,
  status TEXT NOT NULL,
  snapshot_id TEXT NOT NULL,
  source JSONB NOT NULL,
  ci JSONB NOT NULL,
  actor TEXT NOT NULL,
  commit_hash TEXT NOT NULL,
  workflow_path TEXT NOT NULL,
  snapshot_commit_hash TEXT NOT NULL,
  created_at TIMESTAMP NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_requests_updated_at ON requests(updated_at DESC);
CREATE INDEX IF NOT EXISTS idx_requests_active_updated_at ON requests(updated_at DESC) WHERE status NOT IN ('completed', 'failed', 'cancelled');
CREATE INDEX IF NOT EXISTS idx_request_events_request_id_occurred_at ON request_events(request_id, occurred_at);
CREATE INDEX IF NOT EXISTS idx_request_events_occurred_at ON request_events(occurred_at DESC);
CREATE INDEX IF NOT EXISTS idx_workflow_executions_ready ON workflow_executions(run_at, created_at) WHERE status = 'ready';
CREATE INDEX IF NOT EXISTS idx_workflow_executions_expired_leases ON workflow_executions(lease_expires_at) WHERE status = 'leased';
CREATE INDEX IF NOT EXISTS idx_workflow_executions_request ON workflow_executions(request_id);
CREATE INDEX IF NOT EXISTS idx_workflow_executions_waiting_topic ON workflow_executions(waiting_topic, updated_at) WHERE status = 'waiting';
CREATE INDEX IF NOT EXISTS idx_workflow_snapshots_commit_hash ON workflow_snapshots(commit_hash, published_at);
CREATE INDEX IF NOT EXISTS idx_workflow_snapshots_source_graph_hash_revision ON workflow_snapshots(source_graph_hash, revision DESC);

ALTER TABLE workflow_executions SET (
  autovacuum_vacuum_scale_factor = 0.02,
  autovacuum_analyze_scale_factor = 0.02,
  autovacuum_vacuum_threshold = 1000,
  autovacuum_analyze_threshold = 1000
);

-- +goose Down

DROP TABLE IF EXISTS workflow_deployments;
DROP TABLE IF EXISTS workflow_runtime;
DROP TABLE IF EXISTS workflow_snapshots;
DROP TABLE IF EXISTS service_call_results;
DROP TABLE IF EXISTS workflow_executions;
DROP TABLE IF EXISTS request_events;
DROP TABLE IF EXISTS requests;
