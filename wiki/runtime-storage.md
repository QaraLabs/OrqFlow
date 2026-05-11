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

When the background runner advances a request, it loads the snapshot by `workflowSnapshotId`. If older data lacks that field, it can fall back to `workflowCommitHash`. New deployments affect only new requests unless an operator explicitly teleports a request to another snapshot/commit.

## Deployment Atomicity

`PublishDeployment` writes these changes in one DB transaction:

- upsert row in `workflow_snapshots`;
- upsert `workflow_runtime` row named `default` with active snapshot and runtime status;
- insert row in `workflow_deployments`.

The active runtime pointer and deployment audit cannot diverge within a successful deployment transaction.

`PublishSnapshot` is the lower-level path that writes a snapshot plus active runtime pointer without a deployment audit row.

## Runtime Events

Runtime transitions append request events to `request_events`. Current event types include:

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
- `request_failed`
- `request_completed`
- `token_killed`
- `request_teleported`
- `operator_cancelled`
- `operator_restarted`
- `receive_message_accepted`
- `timer_scheduled`
- `timer_fired`
- `execution_cancelled_by_finish`

The operator API exposes recent events through `/api/v1/operator/runtime` and `/api/v1/operator/stream`, and request-specific recent history through `GET /api/v1/requests/{requestId}`.

## Schema Overview

Current design-phase schema lives in `apps/backend/db/migrations/001_init.sql`.

`requests`:

- primary key `request_id`;
- workflow identity columns `workflow_name`, `workflow_snapshot_id`, `workflow_commit_hash`, `workflow_short_commit_hash`, `workflow_source_ref`;
- status, context JSONB, blocks JSONB, executions JSONB, optional incident JSONB, metadata JSONB, revision, timestamps.

`request_events`:

- primary key `event_id`;
- request/execution ids, event type, message, payload JSONB, correlation id, occurrence timestamp.

`workflow_snapshots`:

- primary key `snapshot_id`;
- commit/display identity, source ref, source graph hash, source graph JSONB, revision, lifecycle, runtime definition JSONB, source contract text, validation JSONB, publish/update timestamps.

`workflow_runtime`:

- primary key `name` with current `default` row;
- active snapshot id, active commit hash, runtime status JSONB.

`workflow_deployments`:

- deployment id, status, snapshot id, deployment source JSONB, CI JSONB, actor, submitted commit hash, workflow path, snapshot commit hash, creation timestamp.

`schema_migrations` records applied migration files.

## Indexes

The initial schema includes:

- `idx_requests_updated_at` for general request list ordering.
- `idx_requests_active_updated_at` partial index for active/non-terminal request scans.
- `idx_request_events_request_id_occurred_at` for request detail history.
- `idx_request_events_occurred_at` for recent global event streams.
- `idx_workflow_snapshots_commit_hash` for commit-hash lookup and display/filter compatibility.
- `idx_workflow_snapshots_source_graph_hash_revision` for deployment revision calculation by source graph hash.

These indexes match the current operator/runtime query paths. When query shape changes, validate index usefulness with `EXPLAIN ANALYZE` before expanding the schema.

## Migration Policy

OrqFlow is still in a design-phase schema model:

- generated SQLC files are committed;
- schema and query changes require regeneration;
- the current local schema lives in `001_init.sql`;
- local DB/runtime state can be reset with `task clean APPROVE=y`.

Do not assume production-style forward-only migration history yet. For local development, reset and recreate the Compose volume when schema shape changes.

## Related Pages

- [Runtime API](./api.md)
- [Commands](./commands.md)
- [Examples](./examples.md)
- [Contract DSL](./contract-dsl.md)
