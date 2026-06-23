# Runtime API

The runtime API is implemented in `apps/backend/internal/httpapi`. It exposes health probes, workflow reads, deployments, request operations, operator views/actions, and generated OpenAPI for the active workflow.

## System Routes

- `GET /healthz`: process health probe.
- `GET /readyz`: store/runtime readiness. A runtime can be reachable but report `awaiting_workflow` until the first deployment.
- `GET /metrics`: Prometheus text endpoint with runtime availability.
- `GET /api/v1/system/info`: build/system metadata.
- `GET /api/v1/openapi.json`: generated OpenAPI for the active workflow. Returns `no_active_workflow` when no workflow is deployed.

## Workflow And Deployment Routes

- `GET /api/v1/workflow`: active workflow snapshot, including `snapshotId`, `commitHash`, `shortCommitHash`, source metadata, definition, source contract, validation issues, and publication timestamps.
- `POST /api/v1/deployments`: deploy and activate a workflow snapshot.

Git deployment payload:

```json
{
  "activate": true,
  "source": {
    "type": "git",
    "remote": "https://github.com/QaraLabs/test-backend.git",
    "commitHash": "36bdb1e0f0c1a2b3c4d5e6f708192aabbccddeeff",
    "branch": "main",
    "path": "workflow.orq"
  },
  "ci": {
    "provider": "github-actions",
    "runId": "123456789",
    "runUrl": "https://github.com/QaraLabs/test-backend/actions/runs/123456789",
    "job": "deploy"
  },
  "actor": "romanv"
}
```

Local deployment payload:

```json
{
  "activate": true,
  "source": {
    "type": "local",
    "path": "examples/orders-mini/workflow.orq",
    "content": "syntax = \"orq/v1\"\n..."
  },
  "actor": "romanv"
}
```

When `ORQFLOW_CONTROL_TOKEN` is set, deployment requires `Authorization: Bearer <token>`. When `ORQFLOW_CONTROL_TOKEN` is unset, `ORQFLOW_DEPLOY_TOKEN` remains a legacy deployment-only fallback. The server clears inline `content` from the deployment audit response.
Only `POST /api/v1/deployments` uses the legacy deployment-token gate; the control token also gates `/api/v1/operator/*`.

## Request Routes

- `POST /api/v1/requests`: create a request from the active workflow `start` receiver payload.
- `GET /api/v1/requests`: list requests.
- `GET /api/v1/requests/{requestId}`: request detail with recent events.
- `POST /api/v1/requests/{requestId}/executions/{executionId}/messages/{topic}`: deliver a `wait Receiver` payload to a waiting execution.
- `POST /tasks/{taskTopic}/complete`: complete a v1 `task` block from a generated or external UI.
- `POST /api/v1/tasks/{taskTopic}/complete`: runtime API alias for the same task completion operation.

Requests include `workflowSnapshotId`, `workflowCommitHash`, `workflowShortCommitHash`, `workflowSourceRef`, `status`, `revision`, `context`, `blocks`, `activeExecutions`, optional `incident`, optional `events`, and timestamps.

`GET /api/v1/requests` returns the most recently updated requests and accepts `pageSize`, capped at 100.

Receive messages accept:

```json
{
  "payload": {
    "approved_by": "22222222-2222-2222-2222-222222222222",
    "approved": true,
    "comment": "approved"
  }
}
```

Task completion accepts:

```json
{
  "requestId": "req_...",
  "taskId": "task_...",
  "output": {
    "approved": true
  }
}
```

Payload fields are merged into request context. Top-level system keys beginning with `_` are reserved.

## Operator Routes

When `ORQFLOW_CONTROL_TOKEN` is set, all `/api/v1/operator/*` routes require `Authorization: Bearer <token>`. When unset, local/dev operator routes stay open.

- `GET /api/v1/operator/runtime`: runtime summary, active workflow definition, validation, request counts, service topics, recent events, recent logs, and create-request capability.
- `GET /api/v1/operator/runtime/queue`: execution queue summary grouped by status, including counts and oldest/next lease timestamps.
- `GET /api/v1/operator/workers`: worker lease summary grouped by worker id.
- `GET /api/v1/operator/stream`: recent request events.
- `GET /api/v1/operator/logs`: in-memory recent runtime logs.
- `GET /api/v1/operator/topics`: receiver/cube topic usage, deprecation metadata, active/waiting counts, workflow commit hashes, and `safeToRemove`.
- `GET /api/v1/operator/requests`: request list. Accepts `pageSize`, capped at 100.
- `POST /api/v1/operator/requests`: create a request through the operator UI when `ORQFLOW_OPERATOR_CREATE_REQUESTS=true`; otherwise returns `operator_create_disabled`.
- `GET /api/v1/operator/requests/search`: paged request search.
- `POST /api/v1/operator/requests/{requestId}/actions`: cancel or restart a request.
- `POST /api/v1/operator/requests/{requestId}/teleport`: move a request to a target block, optionally on another workflow snapshot or commit.

Search query parameters:

- `tab`: `active`, `incidents`, or `history`.
- `workflowCommitHash`: a concrete commit/display hash or `all`.
- `requestSearch`: text search over request fields/context.
- `executionSearch`: text search over execution/block fields.
- `page`: positive page number.
- `pageSize`: positive page size, capped at 100.

Operator action payload:

```json
{
  "action": "cancel",
  "expectedRevision": 7
}
```

Restart uses `action: "restart"` and is valid for restartable incidents. `expectedRevision` enables optimistic concurrency; mismatches return `conflict`.

Teleport payload:

```json
{
  "targetWorkflowSnapshotId": "5b7f5f4c...",
  "targetWorkflowCommitHash": "36bdb1e0f0c1a2b3c4d5e6f708192aabbccddeeff",
  "targetBlockId": "manual-review"
}
```

`targetBlockId` is required. `targetWorkflowSnapshotId` wins when supplied, then `targetWorkflowCommitHash`, then the request's current pinned snapshot. Teleport cancels current active executions, updates workflow identity fields if needed, activates a new execution at the target block, and records `request_teleported`.

Queue summary response:

```json
{
  "statuses": [
    {
      "status": "ready",
      "count": 12,
      "oldestRunAt": "2026-05-11T08:00:00Z"
    },
    {
      "status": "leased",
      "count": 3,
      "nextLeaseExpiry": "2026-05-11T08:00:30Z"
    }
  ]
}
```

Worker summary response:

```json
[
  {
    "workerId": "worker-a",
    "leasedCount": 3,
    "lastSeenAt": "2026-05-11T08:00:01Z",
    "nextLeaseExpiry": "2026-05-11T08:00:30Z"
  }
]
```

## Standard Error Codes

Errors use:

```json
{
  "error": {
    "code": "invalid_request",
    "message": "..."
  }
}
```

Known codes:

- `internal_error`
- `no_active_workflow`
- `not_found`
- `conflict`
- `invalid_request`
- `validation_failed`
- `invalid_deployment`
- `unauthorized`
- `operator_create_disabled`

## Workflow Definition Shape

`GET /api/v1/workflow` and `GET /api/v1/operator/runtime` expose graph nodes as `blocks`. Clients should use `outgoing[]` edges rather than old single-next assumptions.

```json
{
  "id": "price",
  "title": "PriceOrder",
  "kind": "service",
  "color": "blue",
  "topic": "price-order",
  "retry": { "maxAttempts": 3, "backoff": "1s" },
  "outgoing": [
    {
      "id": "price->reprice-loop",
      "from": "price",
      "to": "reprice-loop",
      "annotation": "Pricing result may request a reprice"
    }
  ]
}
```

Final v1 DSL blocks are authored as `start`, `call`, `task`, `wait`, `choose`, `fork`, `join`, `race`, `repeat`, and `end`. API clients should prefer the graph `kind`, `outgoing[]`, terminal status, and route metadata rather than deriving behavior from source syntax names.

Legacy compatibility: older persisted block-kind values may still appear for already published snapshots and generated compatibility payloads. Treat those values as runtime representation details, not as the primary `.orq` v1 authoring syntax.

## Service Task Dispatch

Service cubes are executed through `POST {backendBaseURL}/services/{topic}`. `backendBaseURL` is selected from the cube block backend name and runtime `ORQFLOW_BACKENDS` config. Cubes without `backend` use `default`, which falls back to `ORQFLOW_BACKEND_URL`. The runtime sends:

- `requestId`
- `executionId`
- `blockId`
- `topic`
- `backend`
- `context`
- `input`

The request includes `X-Request-ID` and `Idempotency-Key`. The idempotency key is `requestId:executionId:blockId`; service handlers should use it to deduplicate durable side effects.

See [Runtime and Storage](./runtime-storage.md) for snapshot pinning and [Examples](./examples.md) for a live API driver.
