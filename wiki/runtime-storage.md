# Runtime And Storage

OrqFlow is deploy-driven. The runtime starts without an active workflow, deployments publish immutable workflow snapshots, and requests are pinned to the snapshot that was active at creation time.

## Snapshot Lifecycle

1. `orqflow deploy` or `POST /api/v1/deployments` submits a deployment source.
2. The runtime loads the `.orq` source from a git remote/commit or from local inline content.
3. `orqcontract` validates DSL shape.
4. The backend workflow layer builds and validates runtime graph metadata.
5. Source metadata is computed:
   - git deployments use the submitted git commit as `commitHash`;
   - local deployments use `local:<sourceGraphHash>`;
   - resolved multi-file graphs can use `graph:<sourceGraphHash>`.
6. The runtime builds a `WorkflowSnapshot`.
7. Storage writes the snapshot, active runtime pointer, and deployment audit row in one transaction.

If a deployment matches the already active `snapshotId`, the deployment status is `unchanged`; otherwise it is `active`.

## Identity

- `snapshotId`: internal runtime identity. It is the source graph hash and is stored on requests as `workflowSnapshotId`.
- `workflowCommitHash`: request field copied from the snapshot for display/source compatibility.
- `commitHash`: workflow snapshot display/source identity shown by API, CLI, and UI.
- `shortCommitHash`: display helper. Git hashes are first eight characters; `local:` and `graph:` prefixes are preserved, for example `local:abcd1234`.
- `sourceRef`: human-readable source, such as `local:examples/orders-mini/workflow.orq` or `git+<remote>@<commit>:<path>`.
- `sourceGraphHash`: hash of resolved source graph content/refs.

Use `snapshotId` for internal pins and exact workflow lookup. Use `commitHash`/`shortCommitHash` for operator-facing source identity.

## Request Pinning

Request creation reads the active snapshot and writes:

- `workflow_snapshot_id`
- `workflow_commit_hash`
- `workflow_short_commit_hash`
- `workflow_source_ref`

The runtime also writes system context values under `workflow.snapshotId`, `workflow.commitHash`, `workflow.shortCommitHash`, and `workflow.sourceRef`.

When a worker advances an execution, it loads the request and the pinned snapshot by `workflowSnapshotId`. New deployments affect only new requests unless an operator explicitly teleports a request to another snapshot/commit.

## Execution Queue And Worker Leases

The worker path is coordinated through Postgres, not process-local memory:

1. Request creation writes the request row and an initial `workflow_executions` row.
2. Worker processes claim ready rows with `FOR UPDATE SKIP LOCKED`.
3. A claimed row moves to `leased` and records `lease_owner`, `lease_expires_at`, and an incremented attempt.
4. The worker loads the request and workflow snapshot, executes one transition, then writes request state, execution queue state, and events.
5. Waiting receives move to `waiting`; timers move to `ready` with a future `run_at`; terminal requests mark live execution rows as terminal.

This lets many worker processes run concurrently against the same database. A live lease prevents duplicate execution. An expired lease can be reclaimed by another worker after `ORQFLOW_WORKER_LEASE_TTL`.

The request JSON still exposes `activeExecutions` for API/UI compatibility, but worker ownership is stored in `workflow_executions`.

## Service Call Idempotency

Service cube execution is protected by `service_call_results`.

- The idempotency key is `requestId:executionId:blockId`.
- The HTTP executor sends it as `Idempotency-Key`.
- Before an external call, the runtime reserves a service-call row.
- If a completed result already exists, the runtime reuses it and does not dispatch HTTP again.
- Downstream services should also treat `Idempotency-Key` as their durable side-effect key.

## Deployment Atomicity

`PublishDeployment` takes a transaction-level advisory lock, then writes these changes in one DB transaction:

- upsert row in `workflow_snapshots`;
- upsert `workflow_runtime` row named `default` with active snapshot and runtime status;
- insert row in `workflow_deployments`.

The active runtime pointer and deployment audit cannot diverge within a successful deployment transaction.

`PublishSnapshot` is the lower-level path that writes a snapshot plus active runtime pointer without a deployment audit row.

Snapshot rows are immutable by `snapshot_id`. Rewriting an existing `snapshot_id` with different content is rejected; an identical write is treated as a no-op.

Migrations also take a transaction-level advisory lock before reading and applying migration files. This keeps concurrent app starts from applying the same schema migration twice.

## Runtime Events

Runtime transitions append request events to `request_events`. Event type strings are stable compatibility values for API consumers. Some names keep legacy compatibility vocabulary even though new `.orq` source should use final v1 DSL block names:

- `request_created`
- `step_activated`
- `step_completed`
- `step_waiting`
- `incident_created`
- `service_topic_dispatch`
- `service_topic_result`
- `service_topic_retry_scheduled`
- `service_topic_failed`
- `service_topic_error_routed`
- `gateway_routed`
- `loop_routed`
- `parallel_routed`
- `inclusive_routed`
- `request_failed`
- `request_completed`
- `token_killed`
- `request_teleported`
- `operator_cancelled`
- `operator_restarted`
- `receive_message_accepted`
- `timer_scheduled`
- `timer_fired`
- `task_created`
- `task_completed`
- `join_waiting`
- `join_completed`
- `race_started`
- `race_won`
- `race_cancelled`
- `rollback_started`
- `rollback_step_completed`
- `execution_cancelled_by_finish`

The operator API exposes recent events through `/api/v1/operator/runtime` and `/api/v1/operator/stream`, and request-specific recent history through `GET /api/v1/requests/{requestId}`.

## Schema Overview

The immutable baseline schema lives in `apps/backend/db/migrations/001_init.sql`.

`requests`:

- primary key `request_id`;
- workflow identity columns `workflow_name`, `workflow_snapshot_id`, `workflow_commit_hash`, `workflow_short_commit_hash`, `workflow_source_ref`;
- status, context JSONB, blocks JSONB, executions JSONB, optional incident JSONB, metadata JSONB, revision, timestamps.

`request_events`:

- primary key `event_id`;
- request/execution ids, event type, message, payload JSONB, correlation id, occurrence timestamp.

`workflow_executions`:

- primary key `execution_id`;
- request id, workflow snapshot id, block id, execution status, `run_at`, optional waiting topic, lease owner, lease expiry, attempt, idempotency key, timestamps.

`service_call_results`:

- primary key `idempotency_key`;
- request id, execution id, block id, status, response JSONB, error, timestamps.

`workflow_snapshots`:

- primary key `snapshot_id`;
- commit/display identity, source ref, source graph hash, source graph JSONB, revision, lifecycle, runtime definition JSONB, source contract text, validation JSONB, publish/update timestamps.

`workflow_runtime`:

- primary key `name` with current `default` row;
- active snapshot id, active commit hash, runtime status JSONB.

`workflow_deployments`:

- deployment id, status, snapshot id, deployment source JSONB, CI JSONB, actor, submitted commit hash, workflow path, snapshot commit hash, creation timestamp.

`goose_db_version` records applied migration versions. `goose_migration_checksums` records the applied file name and checksum for each version. Startup fails if an already-applied migration file changes on disk.

## Indexes

The initial schema includes:

- `idx_requests_updated_at` for general request list ordering.
- `idx_requests_active_updated_at` partial index for active/non-terminal request scans. Cancelled requests are terminal and are excluded.
- `idx_request_events_request_id_occurred_at` for request detail history.
- `idx_request_events_occurred_at` for recent global event streams.
- `idx_workflow_executions_ready` partial index for ready execution claim ordering.
- `idx_workflow_executions_expired_leases` partial index for reclaimable leases.
- `idx_workflow_executions_request` for request-to-execution lookups.
- `idx_workflow_executions_waiting_topic` partial index for receive-topic wakeups.
- `idx_workflow_snapshots_commit_hash` for commit-hash lookup and display/filter compatibility.
- `idx_workflow_snapshots_source_graph_hash_revision` for deployment revision calculation by source graph hash.

These indexes match the current operator/runtime query paths. The Postgres e2e suite seeds representative ready, leased, waiting, completed, and incident execution rows and asserts hot-path plans with `EXPLAIN (ANALYZE, BUFFERS)`.

`workflow_executions` also has aggressive autovacuum/analyze settings because workers update lease/status rows frequently. Append-heavy tables such as `request_events` should be partitioned by time once event volume makes retention or vacuum pressure visible.

## Migration Policy

OrqFlow uses goose-backed forward-only migration history:

- generated SQLC files are committed;
- schema and query changes require regeneration;
- `001_init.sql` is the immutable baseline for new databases;
- SQL migration files must include goose annotations such as `-- +goose Up`;
- applied migration versions are tracked in `goose_db_version`;
- applied migration checksums are stored in `goose_migration_checksums`;
- startup fails when an already-applied migration file changes;
- new schema changes after the baseline must be added as `002_*` and later forward migrations.

Local development can still use `task clean APPROVE=y` to clear Compose state when needed, but committed schema changes should be represented as forward migrations rather than editing an applied migration.

## Related Pages

- [Runtime API](./api.md)
- [Commands](./commands.md)
- [Examples](./examples.md)
- [Contract DSL](./contract-dsl.md)
