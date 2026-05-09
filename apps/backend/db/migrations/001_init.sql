CREATE TABLE IF NOT EXISTS schema_migrations (
  version BIGINT PRIMARY KEY,
  name TEXT NOT NULL,
  applied_at TIMESTAMP NOT NULL DEFAULT NOW()
);

CREATE TABLE IF NOT EXISTS requests (
  request_id TEXT PRIMARY KEY,
  workflow_name TEXT NOT NULL,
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

CREATE TABLE IF NOT EXISTS workflow_snapshots (
  commit_hash TEXT PRIMARY KEY,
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
  active_commit_hash TEXT,
  status JSONB NOT NULL
);

CREATE TABLE IF NOT EXISTS workflow_deployments (
  deployment_id TEXT PRIMARY KEY,
  status TEXT NOT NULL,
  source JSONB NOT NULL,
  ci JSONB NOT NULL,
  actor TEXT NOT NULL,
  commit_hash TEXT NOT NULL,
  workflow_path TEXT NOT NULL,
  snapshot_commit_hash TEXT NOT NULL,
  created_at TIMESTAMP NOT NULL
);

CREATE INDEX IF NOT EXISTS idx_requests_status_updated_at ON requests(status, updated_at);
CREATE INDEX IF NOT EXISTS idx_requests_workflow_commit_hash ON requests(workflow_commit_hash, status);
CREATE INDEX IF NOT EXISTS idx_request_events_request_id_occurred_at ON request_events(request_id, occurred_at);
CREATE INDEX IF NOT EXISTS idx_workflow_deployments_created_at ON workflow_deployments(created_at);
