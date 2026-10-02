CREATE TABLE IF NOT EXISTS requests (
  request_id TEXT PRIMARY KEY,
  business_key TEXT NOT NULL DEFAULT '',
  idempotency_key TEXT NOT NULL DEFAULT '',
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
  topic TEXT NOT NULL,
  input JSONB NOT NULL DEFAULT '{}'::jsonb,
  status TEXT NOT NULL,
  response JSONB,
  error TEXT,
  error_code TEXT,
  worker_id TEXT,
  lease_token TEXT,
  lease_expires_at TIMESTAMPTZ,
  attempt INTEGER NOT NULL DEFAULT 0,
  available_at TIMESTAMPTZ NOT NULL DEFAULT NOW(),
  created_at TIMESTAMPTZ NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS message_inbox (
  workflow_id TEXT NOT NULL,
  message_id TEXT PRIMARY KEY,
  request_id TEXT NOT NULL DEFAULT '',
  business_key TEXT NOT NULL DEFAULT '',
  topic TEXT NOT NULL,
  payload JSONB NOT NULL,
  received_at TIMESTAMPTZ NOT NULL,
  expires_at TIMESTAMPTZ NOT NULL,
  consumed_at TIMESTAMPTZ,
  consumed_request_id TEXT NOT NULL DEFAULT '',
  consumed_execution_id TEXT NOT NULL DEFAULT ''
);

ALTER TABLE service_call_results ADD COLUMN IF NOT EXISTS error_code TEXT;

CREATE TABLE IF NOT EXISTS workflow_snapshots (
  snapshot_id TEXT PRIMARY KEY,
  workflow_id TEXT NOT NULL,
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

CREATE TABLE IF NOT EXISTS active_workflows (
  workflow_id TEXT PRIMARY KEY,
  active_snapshot_id TEXT NOT NULL,
  updated_at TIMESTAMPTZ NOT NULL
);

CREATE TABLE IF NOT EXISTS workflow_deployments (
  deployment_id TEXT PRIMARY KEY,
  workflow_id TEXT NOT NULL,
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
CREATE INDEX IF NOT EXISTS idx_requests_business_key ON requests(business_key) WHERE business_key <> '';
CREATE UNIQUE INDEX IF NOT EXISTS idx_requests_workflow_idempotency_key ON requests(workflow_name, idempotency_key) WHERE idempotency_key <> '';
CREATE INDEX IF NOT EXISTS idx_requests_status_updated_at ON requests(status, updated_at DESC);
CREATE INDEX IF NOT EXISTS idx_request_events_request_id_occurred_at ON request_events(request_id, occurred_at);
CREATE INDEX IF NOT EXISTS idx_request_events_occurred_at ON request_events(occurred_at DESC);
CREATE INDEX IF NOT EXISTS idx_workflow_executions_status_run_at ON workflow_executions(status, run_at, created_at);
CREATE INDEX IF NOT EXISTS idx_workflow_executions_status_lease_expiry ON workflow_executions(status, lease_expires_at);
CREATE INDEX IF NOT EXISTS idx_workflow_executions_request ON workflow_executions(request_id);
CREATE INDEX IF NOT EXISTS idx_workflow_executions_status_waiting_topic ON workflow_executions(status, waiting_topic, updated_at);
CREATE INDEX IF NOT EXISTS idx_service_jobs_activation ON service_call_results(status, topic, available_at, created_at);
CREATE INDEX IF NOT EXISTS idx_message_inbox_pending ON message_inbox(topic, received_at) WHERE consumed_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_message_inbox_workflow_target ON message_inbox(workflow_id, request_id, business_key, topic) WHERE consumed_at IS NULL;
CREATE INDEX IF NOT EXISTS idx_message_inbox_expiration ON message_inbox(expires_at);
CREATE INDEX IF NOT EXISTS idx_workflow_snapshots_commit_hash ON workflow_snapshots(commit_hash, published_at);
CREATE INDEX IF NOT EXISTS idx_workflow_snapshots_source_graph_hash_revision ON workflow_snapshots(source_graph_hash, revision DESC);
CREATE INDEX IF NOT EXISTS idx_workflow_snapshots_workflow_graph_revision ON workflow_snapshots(workflow_id, source_graph_hash, revision DESC);
CREATE INDEX IF NOT EXISTS idx_workflow_snapshots_workflow_revision ON workflow_snapshots(workflow_id, revision DESC);
CREATE INDEX IF NOT EXISTS idx_workflow_deployments_workflow_created_at ON workflow_deployments(workflow_id, created_at DESC);

ALTER TABLE workflow_executions SET (
  autovacuum_vacuum_scale_factor = 0.02,
  autovacuum_analyze_scale_factor = 0.02,
  autovacuum_vacuum_threshold = 1000,
  autovacuum_analyze_threshold = 1000
);
