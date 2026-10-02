# OrqFlow guide

This guide describes the behavior implemented in the current repository. The
short path to a running local system is in the [root README](../README.md).

## How OrqFlow works

OrqFlow accepts typed `.orq` contracts, explicit `.orq.json` graphs and supported
Camunda BPMN. See [BPMN migration](bpmn.md) for the import pipeline and
[architecture](architecture.md) for graph identity and execution semantics.
The language reference below describes typed `.orq` contracts.

OrqFlow turns one versioned workflow into four things:

1. a validated workflow definition;
2. an immutable runtime snapshot stored in Postgres;
3. an HTTP API for starting and operating requests;
4. optional generated Go types, request starters, and external-worker bindings.

Each deployed `.orq` file must contain exactly one `flow`; native graphs have one
workflow and BPMN imports one executable process. Its exact, case-sensitive
name or process ID is the `workflowId`. A deployment activates a new snapshot for that one
workflow. New requests use it; existing requests remain pinned to the snapshot
with which they started.

The runtime advances durable execution state in Postgres. It can run API and
engine work in one process (`ORQFLOW_ROLE=all`) or in separate `api` and
`engine` processes sharing the database. Business code runs outside the
runtime and pulls leased jobs from the jobs API.

## Run the repository locally

All project tools come from the Nix development shell:

```sh
nix develop
cp .env.example .env
task setup
task generate
task example
```

`task example` builds the runtime and example worker, starts Postgres through
Docker Compose when the default local database is unavailable, starts one
OrqFlow backend, deploys all bundled workflows, runs the worker, and starts
Vite. Open:

- <http://127.0.0.1:5173/> for workflow requests and incidents;
- <http://127.0.0.1:5173/jobs> for external jobs;
- <http://127.0.0.1:5173/swagger> for the generated per-workflow API.

Stop the example with Ctrl+C. The backend API listens on
<http://127.0.0.1:17400> by default.

Useful repository commands:

| Command | Purpose |
| --- | --- |
| `task setup` | Install the `apps/web` pnpm dependencies. |
| `task generate` | Regenerate committed sqlc output and example worker bindings. |
| `task build` | Build `orqflow`, `orqc`, `orqlsp`, and the web app. |
| `task test` | Run all Go and web tests. |
| `task lint` | Run sqlc vet, Go linters, web lint, and type-check. |
| `task check` | Run `task test` followed by `task lint`. |
| `task fmt` | Format Go and web sources. |
| `task clean APPROVE=y` | Stop Compose and remove local runtime/build artifacts. |

## Contract language

Every contract starts with a syntax version and package:

```orq
syntax = "orq/v1"

package example.orders.v1
option go_package = "example.com/project/gen/orders;orders"
```

`go_package` is needed when generating Go code. Contracts may import another
`.orq` file with an alias and refer to its declarations with qualified names:

```orq
import "../shared/types.orq" shared
```

Imports are resolved from the importing file. Git imports also accept
`host/repository/path.orq@ref`; without a ref OrqFlow tries `main`, then
`master`, and caches the fetched repository. Import cycles and duplicate
aliases are rejected. A remotely fetched contract cannot itself contain
imports, and imported `task` declarations are not currently merged.

### Data declarations

The language supports `type` aliases, `entity`, `command`, `event`, ordinary
`type` records, and `enum`. Fields have stable positive numeric tags. Names and
tags must be unique within a declaration.

```orq
type OrderID = string

enum Priority {
  PRIORITY_UNSPECIFIED = 0
  PRIORITY_HIGH = 1
}

command SubmitOrder {
  order_id: OrderID = 1
  lines: string[] = 2
  priority: Priority = 3
}

event OrderAccepted {
  order_id: OrderID = 1
}
```

Built-in scalar types are `uuid`, `string`, `bool`, `bytes`, `int`, `int32`,
`int64`, `uint`, `uint32`, `uint64`, `float32`, `float64`, and `decimal`.
Append `[]` for a repeated field. `@deprecated("reason")` is accepted on most
declarations, fields, and enum values and is preserved in contract metadata;
generated Go deprecation comments cover records and fields, enums and values,
and cubes.

### Receivers, cubes, and tasks

A `receiver` declares an HTTP input. The entry receiver may derive the request
business/idempotency key from one payload field:

```orq
receiver SubmitOrderReceiver {
  accepts SubmitOrder
  returns OrderAccepted
  idempotency_key = order_id
}
```

A `cube` declares external worker work. Its name becomes the worker topic in
kebab case. Technical failures use the retry policy and then `on_fail`;
declared business errors can route through `on_error` without consuming a
technical retry.

```orq
cube ReserveStock {
  input SubmitOrder
  output OrderAccepted
  error OUT_OF_STOCK
  on_error OUT_OF_STOCK -> rejected
  on_fail -> failed

  retry {
    max_attempts = 3
    backoff = 5s
  }
}
```

A `task` is durable manual work completed through the task API. It may declare
an output and timeout:

```orq
task ReviewOrder {
  input SubmitOrder
  output OrderAccepted
  timeout = P2D
}
```

### Flow steps

A flow contains one `start` and named blocks connected with `->`. Names are
normalized to kebab-case block IDs in runtime responses.

| Step | Behavior |
| --- | --- |
| `start Receiver -> target` | Validates the request payload and activates `target`. |
| `set name { ... } -> target` | Writes JSON literals or `${context.path}` values into request context. |
| `call name Cube -> target` | Creates a durable external job and waits for its result. |
| `task name Task -> target` | Creates durable manual work and waits for task completion. |
| `wait name Receiver timeout duration -> target` | Waits for a correlated message, with a required timeout. |
| `wait name 5s -> target` | Waits until a durable timer expires. |
| `choose name { ... }` | Selects the first true conditional route or its default; `mode many` activates every matching route. |
| `fork name { ... }` | Activates every listed branch. |
| `join name wait all|any|quorum N { ... } -> target` | Joins named branch arrivals. An arrival may be `optional`. |
| `race name { ... }` | Continues through the first matching message or timer and cancels the losers. |
| `repeat name timeout duration -> target { ... }` | Repeats after a delay while a condition holds, or exits. |
| `scope name { ... }` | Groups blocks under interrupting timers or conditions. |
| `end ok|failure|cancel name [returns path]` | Completes, fails, or cancels the request and cancels sibling executions. |

Conditions use context paths, `true`, `false`, `null`, strings, and numbers.
They support `!`, `==`, `!=`, `>`, `>=`, `<`, `<=`, `&&`, `||`, and
parentheses; the final value must be boolean. Conditional gateways require a
default where no route is guaranteed to match.

```orq
flow OrderFlow {
  start SubmitOrderReceiver -> prepare;

  set prepare {
    attempts = 0;
    order_id = ${order_id};
  } -> reserve;

  call reserve ReserveStock -> decision;

  choose decision {
    when approved == true -> done;
    default -> rejected;
  }

  end ok done returns reserve.output;
  end cancel rejected;
  end failure failed;
}
```

`call` routing can be declared on the cube or customized on the call site with
an `on_error`/`on_fail` block. Do not declare the same error route in both
places. `set` updates nested context paths and raises an incident if a
referenced source path does not exist.

Runtime timers accept Go syntax such as `500ms`, `10s`, and `2h`, the supported
fixed ISO-8601 forms such as `P10D` and `PT30M`, or a context reference such as
`${decision_timeout}`. Calendar months are intentionally unsupported. Cube
retry backoff accepts Go duration syntax only.

Examples of the control-flow forms:

```orq
choose route {
  when total >= 100 -> manual_review;
  default -> accepted;
}

race response {
  on wait DecisionReceiver -> decided;
  on time P1D -> expired;
}

repeat poll timeout P1H -> timed_out {
  again when ready != true after 5s -> check;
  exit when ready == true -> done;
  exit default -> timed_out;
}

scope decision {
  block review;
  block notify;
  after P10D -> expired;
  when rejected == true -> rejected;
}
```

A scope requires at least one block and one interrupt. A block can belong to
only one scope. When an interrupt wins, OrqFlow cancels active scoped
executions and leased or available jobs before activating the target.

## Validate, compare, generate, and deploy

Build the binaries with `task build`.

### `orqc`

```sh
./bin/orqc check workflow.orq
./bin/orqc compatibility old.orq new.orq
./bin/orqc generate workflow.orq path/to/gen
```

- `check` resolves imports and validates the whole contract.
- `compatibility` checks stable package/options plus existing alias targets,
  field names/types/tags, enum names/numbers, receiver input/output, cube and
  task input/output, flow entry receivers, and step kind/cube/receiver identity.
  Additive declarations are allowed.
- `generate` writes Go contract types, typed workflow starters, and cube worker
  registration. Its default output is a `gen` directory beside the input.

The same arguments are available as `--in`, `--out`, `--old`, and `--new`.
`orqlsp` provides editor diagnostics over stdio; Zed and tree-sitter support
live under `editors/`.

### `orqflow`

```sh
./bin/orqflow init
./bin/orqflow validate workflow.orq
./bin/orqflow serve
./bin/orqflow deploy workflow.orq
```

- `init` updates `.gitignore`, creates `.orqflow/`, and creates or merges `.env`
  while preserving existing values.
- `validate` validates one runtime workflow. Add `--payload-file input.json` or
  `--payload-json '{"id":"42"}'` to check the entry payload, and
  `--runtime-env` to resolve the workflow using current runtime configuration.
- `serve --role all|api|engine` starts the requested runtime role.
- `deploy` validates every file before sending any deployment. Normal deploys
  require each file to be tracked, clean, and committed, then send its Git
  remote, commit, branch, actor, and detected CI metadata. `--local` sends the
  current file content for development instead.

Deploy flags are `--url`, `--token`, `--remote`, `--source`, and `--local`.
`--url` defaults to `ORQFLOW_URL`, then `ORQFLOW_API`, then
`http://127.0.0.1:17400`. `--token` defaults to `ORQFLOW_TOKEN`,
`ORQFLOW_CONTROL_TOKEN`, or `ORQFLOW_DEPLOY_TOKEN`.

Deploy several independent workflows in one command:

```sh
./bin/orqflow deploy flows/orders.orq flows/refunds.orq --local
```

The files must have distinct flow names. Redeploying unchanged source returns
an unchanged deployment; changed source creates and activates a new snapshot.

## Start and inspect requests

List active snapshots:

```sh
curl http://127.0.0.1:17400/api/v1/workflows
```

Start a request with raw JSON. The optional business key is immutable:

```sh
curl -X POST http://127.0.0.1:17400/api/v1/workflows/OrderFlow/requests \
  -H 'Content-Type: application/json' \
  -H 'X-OrqFlow-Business-Key: order-42' \
  -d '{"order_id":"order-42","lines":["sku-1"]}'
```

If the entry receiver declares `idempotency_key`, OrqFlow derives the business
key from that payload field. Repeating the same workflow and key returns the
existing request instead of creating another. A supplied header must equal the
derived key.

Inspect requests with `GET /api/v1/requests?pageSize=100` or
`GET /api/v1/requests/{requestId}`. A request records its pinned snapshot ID,
commit, and source reference alongside current context, block and execution
state, optimistic `revision`, and incident details. The detail endpoint also
attaches up to 100 recent events.

Requests end as `completed`, `failed`, or `cancelled`. Technical job errors
retry according to the cube policy. An exhausted error without an `on_fail`
route, or another unhandled runtime error, becomes `incident_restartable` and
records the affected block and execution.

## Messages, variables, and manual tasks

Send a message to a particular waiting execution:

```http
POST /api/v1/requests/{requestId}/executions/{executionId}/messages/{topic}
Content-Type: application/json

{"payload":{"approved":true}}
```

Or correlate by request ID or business key:

```http
POST /api/v1/messages/{topic}
Content-Type: application/json

{"businessKey":"order-42","payload":{"approved":true}}
```

Correlation requires exactly one active waiter for the topic. No match returns
not found; more than one match returns conflict.

For callbacks that can arrive before the receiver starts waiting, publish a
durable message with a stable `messageId`, workflow ID, topic, and exactly one
request ID or business key:

```http
POST /api/v1/messages/decision-received
Content-Type: application/json

{"workflowId":"OrderFlow","businessKey":"order-42","messageId":"decision-42","payload":{"approved":true}}
```

This returns `202 Accepted` with a receipt. If one matching wait is already
active, the message is consumed immediately; otherwise it remains available
until that wait is reached or the message expires. The default TTL is seven
days; `ttlSeconds` may extend it up to thirty days. Repeating the same message
ID and content returns its receipt; reusing that ID for different content
returns `409 Conflict`. A duplicate message does not deliver the same input a
second time.

External systems may set and delete context paths using optimistic revision
checking:

```http
PATCH /api/v1/requests/{requestId}/variables
Content-Type: application/json

{"expectedRevision":7,"set":{"rejected":true},"delete":["temporary_note"]}
```

Complete a manual task by its kebab-case topic:

```http
POST /api/v1/tasks/{taskTopic}/complete
Content-Type: application/json

{"requestId":"...","taskId":"...","output":{"approved":true}}
```

`/tasks/{taskTopic}/complete` is an equivalent public path. The request ID,
task ID, and currently waiting topic must match.

## External workers

At a `call`, the runtime creates a job containing the whole current request
context as `input`. Multiple worker processes can subscribe to the same topic.
Postgres leases each available job to one worker and returns a fencing
`leaseToken`.

The delivery contract is at least once:

- a released or expired lease keeps the same job ID;
- complete, fail, extend, and release require the current lease token;
- handlers must make business side effects idempotent using the job ID;
- a technical failure is retried according to the cube policy;
- a declared `errorCode` with a matching route follows `on_error`; otherwise it
  follows `on_fail` when present or fails the request. Exhausted technical
  retries follow `on_fail` or create a restartable incident.

The generated Go package wraps `packages/go/orqclient`. A direct client looks
like this:

```go
worker := orqclient.New(orqclient.Config{
	BaseURL:     "http://127.0.0.1:17400",
	WorkerID:    "report-worker-1",
	Token:       os.Getenv("ORQFLOW_WORKER_TOKEN"),
	Concurrency: 4,
})
worker.Handle("reserve-stock", func(ctx context.Context, job orqclient.Job) (map[string]any, error) {
	return map[string]any{"reserved": true}, nil
})
log.Fatal(worker.Run(ctx))
```

Return `orqclient.BusinessError{Code: "OUT_OF_STOCK"}` for a declared business
route. The client renews leases while a handler runs and releases work when the
handler is cancelled or the process shuts down gracefully.

Raw worker API:

| Method | Path | Required input |
| --- | --- | --- |
| `POST` | `/api/v1/jobs/activate` | `workerId`, `topics`; optional `maxJobs` (max 100), `leaseDurationMs`, `requestTimeoutMs` (capped at 30s). |
| `POST` | `/api/v1/jobs/{jobId}/complete` | `leaseToken`, `output`. |
| `POST` | `/api/v1/jobs/{jobId}/fail` | `leaseToken` and `error` or `errorCode`. |
| `POST` | `/api/v1/jobs/{jobId}/extend` | `leaseToken`, optional `leaseDurationMs`. |
| `POST` | `/api/v1/jobs/{jobId}/release` | `leaseToken`. |

Activation defaults are one job, a 30-second lease, and a 20-second long poll.
Job bodies reject unknown fields or trailing JSON. A stale, wrong, or expired
lease token returns `409 Conflict`.

Set `ORQFLOW_WORKER_TOKEN` to require `Authorization: Bearer <token>` on these
endpoints.

## Operator UI and API

The `/` console selects an active workflow and shows its graph plus paginated
active, incident, and historical requests. Request search covers ID, status,
current step, and business key. **Start Request** opens a JSON input form with an
optional business key; `/swagger` remains available for inspecting and calling
the generated workflow API.

Opening a request shows its pinned snapshot, status, incident, executions,
context and paginated event history. The execution inspector exposes the active
block, source IDs and mappings, with variable scopes that distinguish process,
local and activity values. Select a graph node to inspect its source details.
Operators can cancel an active request or restart an incident execution;
mutations use the current request revision.

The console also compares workflow snapshots and offers an explicit migration
preview for active requests. Human tasks appear in the task workspace, where
operators can claim and complete assigned work. `/jobs` remains the view for
external worker jobs. The header remembers workflow selection, links to Jobs,
stores or clears the control bearer token locally, and switches light, dark, or
system theme.

`/jobs` summarizes available, leased, and failed jobs and workers, then shows
status, job ID, topic, worker, attempt, availability, lease expiry, and request
ID. `/swagger` selects an active workflow and loads the OpenAPI 3.1 document
generated for its start and ordinary receive routes.

Operator endpoints:

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/api/v1/operator/runtime` | Request counts and recent runtime events. |
| `GET` | `/api/v1/operator/requests?pageSize=100` | Recent requests as the same array returned by `/api/v1/requests`. |
| `GET` | `/api/v1/operator/requests/search` | Filter and page requests with `tab`, `workflowId`, `requestSearch`, `executionSearch`, `page`, and `pageSize`. |
| `GET` | `/api/v1/operator/jobs?pageSize=100` | List recent jobs. |
| `GET` | `/api/v1/operator/tasks?workflowId=...&page=1&pageSize=30` | Page manual tasks for a workflow. |
| `POST` | `/api/v1/operator/tasks/{taskId}/claim` | Claim a task with `expectedRevision` and `assignee`. |
| `POST` | `/api/v1/operator/tasks/{taskId}/complete` | Complete a task with `expectedRevision` and optional `output`. |
| `GET` | `/api/v1/operator/requests/{requestId}/events?page=1&pageSize=50` | Page request history. |
| `GET` | `/api/v1/operator/snapshots/{snapshotId}` | Inspect a stored workflow version. |
| `GET` | `/api/v1/operator/workflows/{workflowId}/versions` | List stored versions. |
| `GET` | `/api/v1/operator/workflows/{workflowId}/compare?from=...&to=...` | Compare two versions. |
| `GET` | `/api/v1/operator/workflows/{workflowId}/overview?snapshotId=...` | Summarize workflow and snapshot activity. |
| `POST` | `/api/v1/operator/requests/{requestId}/migration/preview` | Preview the explicit target snapshot and node mapping. |
| `POST` | `/api/v1/operator/requests/{requestId}/migration` | Apply the migration with `targetSnapshotId`, `mapping`, and `expectedRevision`. |
| `GET` | `/api/v1/operator/stream` | Return recent events as the current polling payload. |
| `POST` | `/api/v1/operator/requests/{requestId}/actions` | `cancel` a request or `restart` an incident execution. |

The [modeler](modeler.md) at `/modeler` edits native graphs and imports BPMN.
`POST /api/v1/modeler/import` accepts `{filename, content}` and returns the
definition, validation issues and optional import report. Unsupported BPMN
returns issues without a partial definition. `POST /api/v1/modeler/validate`
accepts `{definition}`; deployment uses `/api/v1/deployments` after validation.

Set `ORQFLOW_CONTROL_TOKEN` to protect every `/api/v1/operator/` and
`/api/v1/modeler/` endpoint with
a bearer token. The same token takes precedence over the deploy-only token for
`POST /api/v1/deployments`.

## HTTP API summary

| Method | Path | Purpose |
| --- | --- | --- |
| `GET` | `/healthz` | Process liveness. |
| `GET` | `/readyz` | Database readiness and active-workflow state. No active workflow is reported as healthy `awaiting_workflow`. |
| `GET` | `/metrics` | Prometheus-text runtime-up metric. |
| `GET` | `/api/v1/system/info` | Build and runtime system information. |
| `GET` | `/api/v1/workflows` | Active workflow snapshots. |
| `GET` | `/api/v1/workflows/{workflowId}` | One active snapshot and its source/definition. |
| `POST` | `/api/v1/workflows/{workflowId}/requests` | Start a request from raw JSON. |
| `POST` | `/api/v1/deployments` | Validate and activate a Git or local-source deployment. |
| `GET` | `/api/v1/openapi.json?workflowId=...` | Generated OpenAPI 3.1 document. `/openapi.json` is an alias. |
| `GET` | `/api/v1/requests?pageSize=...` | List recent requests. |
| `GET` | `/api/v1/requests/{requestId}` | Full request state and history. |
| `PATCH` | `/api/v1/requests/{requestId}/variables` | Optimistically update context. |
| `POST` | `/api/v1/messages/{topic}` | Correlate a waiting receive by request or business key. |
| `POST` | `/api/v1/requests/{requestId}/executions/{executionId}/messages/{topic}` | Deliver to an exact waiting execution. |
| `POST` | `/api/v1/tasks/{taskTopic}/complete` | Complete a manual task. |

Every request receives or generates `X-Request-ID` and `X-Correlation-ID`
response headers. Correlation IDs from mutating requests are stored on runtime
events. API errors use a JSON `error` object with a stable code and message.

## Configuration

Runtime configuration is read from the environment and a local `.env` file:

| Variable | Default | Meaning |
| --- | --- | --- |
| `ORQFLOW_HTTP_ADDR` | `:17400` | Backend listen address. |
| `ORQFLOW_DATABASE_URL` | local Postgres URL | Shared runtime database. |
| `ORQFLOW_CONTROL_TOKEN` | empty | Bearer token for operator APIs and, when set, deployments. |
| `ORQFLOW_DEPLOY_TOKEN` | empty/template local token | Deploy-only bearer token when no control token is set. |
| `ORQFLOW_WORKER_TOKEN` | empty | Bearer token for worker job APIs. |
| `ORQFLOW_LOG_LEVEL` | `info` | Runtime log level. |
| `ORQFLOW_ROLE` | `all` | `all`, `api`, or `engine`. |
| `ORQFLOW_ENGINE_ID` | generated | Stable engine worker identity when supplied. |
| `ORQFLOW_ENGINE_BATCH_SIZE` | `32` | Executions leased per engine poll. |
| `ORQFLOW_ENGINE_CONCURRENCY` | `4` | Concurrent engine handlers. |
| `ORQFLOW_ENGINE_LEASE_TTL` | `30s` | Engine execution lease. |
| `ORQFLOW_ENGINE_IDLE_POLL_INTERVAL` | `500ms` | Poll interval when idle. |
| `ORQFLOW_ENGINE_BUSY_POLL_INTERVAL` | `100ms` | Poll interval after finding work. |
| `ORQFLOW_DB_MAX_CONNS` | driver default | Postgres pool size. |

The Compose-only `ORQFLOW_POSTGRES_DB`, `ORQFLOW_POSTGRES_USER`,
`ORQFLOW_POSTGRES_PASSWORD`, and `ORQFLOW_POSTGRES_PORT` must agree with the
local database URL. If `ORQFLOW_DATABASE_URL` does not contain the default
`localhost:5432`, `orqflow serve` treats it as an existing database and does
not start Compose.

The web app uses `VITE_ORQFLOW_API_BASE` when set; otherwise it calls the same
origin. During local development Vite proxies the API and health paths to the
backend on `127.0.0.1:17400`.

## Operational guarantees and current boundaries

- Postgres is the durable store and coordination mechanism; there is no message
  broker or in-process business-service host.
- API and engine replicas coordinate with expiring leases and fencing tokens.
- Workflow source changes take effect only after deployment. There is no file
  watcher, default workflow, or `ORQFLOW_WORKFLOW_FILE`.
- A receiver-level `timeout` is currently contract metadata only. Message waits
  must declare their timeout on the `wait` step.
- Operator actions and variable patches support optimistic revisions to
  prevent stale writes; `expectedRevision: 0` disables that check. Job writes
  are fenced by lease tokens instead. Migration and operator task actions
  require a nonzero current revision.
- An empty workflow registry is healthy. Deploy at least one workflow before
  attempting to start a request or generate its OpenAPI document.
- The schema is pre-release and remains squashed in
  `apps/backend/db/migrations/001_init.sql`.
