# Runtime API

The runtime exposes operator and request endpoints from `apps/backend/internal/httpapi`.

## Operator API

- `GET /api/v1/operator/runtime`: runtime summary, workflow definition, validation issues, recent events.
- `GET /api/v1/operator/topics`: receiver/cube topic usage, deprecation metadata, pinned active request counts, and `safeToRemove`.
- `GET /api/v1/operator/requests`: request list.
- `GET /api/v1/operator/requests/search`: paged request search.
- `POST /api/v1/operator/requests/{requestId}/actions`: operator actions such as restart or cancel.
- `POST /api/v1/operator/requests/{requestId}/teleport`: cancel current active executions and activate a target block, optionally in another workflow commit.

## Deployment API

- `POST /api/v1/deployments`: deploy a `.orq` workflow from a git remote or local inline source and activate it after validation.

```json
{
  "activate": true,
  "source": {
    "type": "git",
    "remote": "https://github.com/QaraLabs/test-backend.git",
    "commitHash": "36bdb1e0f0c1a2b3c4d5e6f708192aabbccddeeff",
    "branch": "feature/DEV-env",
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

The payload has no environment field. Each OrqFlow URL/token pair is its own runtime instance.

## Request API

- `POST /api/v1/requests`: create a request from the workflow entry payload.
- `GET /api/v1/requests/{requestId}`: request details.
- `POST /api/v1/requests/{requestId}/executions/{executionId}/messages/{topic}`: deliver a waiting message.

## Workflow Definition Shape

`GET /api/v1/workflow` and `GET /api/v1/operator/runtime` expose the active workflow definition. Blocks are graph nodes. The old single `next` field is not the source of truth; clients should use `outgoing`.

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
      "id": "price->route-order",
      "from": "price",
      "to": "route-order",
      "annotation": "Pricing result drives routing"
    }
  ]
}
```

Timer blocks also expose `duration`, for example `{ "kind": "timer", "duration": "1s" }`. Waiting executions and block states expose `wakeUpAt` when a retry or timer is scheduled.

Loop routes expose `loopRole` as `repeat` or `exit`.

Known block kinds are `start`, `service`, `receive`, `task`, `exclusive_gateway`, `loop_gateway`, `parallel_gateway`, `inclusive_gateway`, `timer`, `subprocess`, `kill`, `finish`, and `default`. `start`, `service`, `receive`, `timer`, `task`, `exclusive_gateway`, `loop_gateway`, `kill`, and `finish` have runtime behavior in the current implementation. `parallel_gateway`, `inclusive_gateway`, `subprocess`, and `default` are rendered intentionally by clients, but reaching them creates a restartable incident until runtime semantics are implemented.

Runtime terminal behavior:

- `finish`: completes the whole request and cancels other active executions.
- `kill`: terminates only the current token. If no active tokens remain, the request completes.

## Topic Usage

`GET /api/v1/operator/topics` helps decide when deprecated backend handlers can be removed:

```json
[
  {
    "topic": "approve-order-receiver",
    "kind": "receiver",
    "name": "ApproveOrderReceiver",
    "deprecated": "Use ApproveOrderReceiverV2",
    "activeRequests": 1,
    "waitingRequests": 1,
    "workflowCommitHashes": ["36bdb1e0f0c1a2b3c4d5e6f708192aabbccddeeff"],
    "safeToRemove": false
  }
]
```

`safeToRemove` is `true` only when there are no non-terminal requests currently depending on that topic.

## Teleport

Teleport is an operator-only repair/migration primitive. Minimal payload:

```json
{
  "targetWorkflowCommitHash": "36bdb1e0f0c1a2b3c4d5e6f708192aabbccddeeff",
  "targetBlockId": "manual-review"
}
```

`targetBlockId` is required. If `targetWorkflowCommitHash` is omitted, the request stays on its current pinned commit. The runtime cancels current active executions, switches the request to the target workflow commit when provided, creates a new active execution at the target block, and records `request_teleported`.

## Modeler API

The modeler command exposes local-only endpoints under `/api/v1/modeler/*`. These endpoints edit the workflow source file and are not part of `serve` runtime editing.
