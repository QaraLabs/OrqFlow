# OrqFlow

> [!IMPORTANT]
> **This project is archived and no longer developed.**
> OrqFlow was built to test a hypothesis. The idea has been abandoned, and the
> repository is kept public and read-only for reference. No further development,
> releases, issue triage or pull request reviews will happen.

OrqFlow is a Go workflow runtime with explicit, versioned execution graphs,
Postgres durability, generated worker bindings and an operator console. Import
Camunda BPMN into `.orq.json`, or author typed contracts in `.orq`. Nested
subprocesses, parallel work, durable waits, boundary events and external workers
share one runtime.

## Components

- `orqflow`: Postgres runtime, HTTP API and operator UI.
- `orqc`: BPMN import, graph/contract validation and Go worker generation.
- `orqlsp`: editor diagnostics for `.orq` files.
- `apps/web`: request, incident and job operations.
- `packages/go/orqclient`: external worker client.
- `packages/go/orqgraph`, `orqbpmn`, `orqexpr`: public graph, import and expression libraries.

Each workflow has its own active immutable snapshot. Running requests stay
pinned to the snapshot selected at creation, so redeploying a workflow affects
only its new requests.

## Documentation

Start with [getting started](docs/getting-started.md), or use the
[Russian local runbook](docs/quickstart-ru.md) for setup and end-to-end cases.
Then read [OrqFlow concepts](docs/concepts.md), the [operator guide](docs/operator-guide.md),
and [workflow version lifecycle](docs/version-lifecycle.md). The focused
[Camunda migration guide](docs/bpmn.md), [execution architecture](docs/architecture.md),
[operations](docs/operations.md), [testing](docs/testing.md), and
[dependency security](docs/security-checks.md) pages cover
deployment and runtime details. The [complete guide](docs/guide.md) is the
language, CLI, and HTTP API reference. Runnable contracts are available under
[`examples/`](examples/README.md).
Go integrations are covered by the [SDK guide](docs/go-sdk.md) and
[typed bindings](docs/typed-bindings.md); [graph diff](docs/graph-diff.md)
documents definition comparison.

## Local development

```sh
nix develop
if [ ! -f .env ]; then cp .env.example .env; fi
task setup
task generate
task example
```

The flake provides development tools. `task setup` installs workspace
dependencies only; repository-built binaries live in ignored `./bin`. With the
default local URL, `orqflow serve` starts the Compose Postgres service when it
is unavailable. To use an existing Postgres instead, set only
`ORQFLOW_DATABASE_URL` to its connection URL; OrqFlow will not start Compose.
`ORQFLOW_POSTGRES_DB`, `ORQFLOW_POSTGRES_USER`, and
`ORQFLOW_POSTGRES_PASSWORD` configure the local container;
`ORQFLOW_POSTGRES_PORT` exposes it. These values must match the local URL when
changed.

`task example` starts one backend and the Vite frontend, deploys the quickstart,
approval, worker, and imported order workflows into that runtime, and serves the web UI at
<http://127.0.0.1:5173>. The routes are `/` for workflow operations, `/jobs`
for the job queue, `/modeler` for workflow editing, and `/swagger` for the API
explorer. See the [workflow modeler guide](docs/modeler.md) for import, editing,
validation and deployment behavior.
It builds the runtime and bundled workers; run `task build` to create all four
CLI/web production build outputs, including `./bin/orqc`.

Deploy one or more workflows:

```sh
./bin/orqflow deploy path/to/first.orq path/to/second.orq --local
```

Import and deploy an existing Camunda process:

```sh
./bin/orqc import-bpmn process.bpmn process.orq.json --report import.json
./bin/orqc generate process.orq.json gen --package process
./bin/orqflow deploy process.orq.json --local
```

The import report accounts for executable elements and rejects unsupported
constructs. [Compatibility scope](docs/bpmn.md) and two larger imported reference
diagrams are included; arbitrary Camunda extensions are not silently accepted.

Generate typed Go worker bindings:

```sh
./bin/orqc generate path/to/workflow.orq path/to/gen
```

The generated package also exposes a typed `Start<Flow>` function that sends
the entry command to OrqFlow over HTTP.

## Workflows and requests

The exact, case-sensitive flow name or BPMN process ID is its `workflowId`. List active
workflow snapshots with `GET /api/v1/workflows` and start a request by ID with
raw JSON:

```http
POST /api/v1/workflows/GreetingFlow/requests
Content-Type: application/json
X-OrqFlow-Business-Key: greeting-42

{"name":"Ada"}
```

There is no default workflow or global runtime status. An empty workflow list
is a healthy awaiting-workflow state. Open `/swagger` to select a deployed
workflow and call every receiver API exposed by it, or fetch its OpenAPI 3.1
document from `/api/v1/openapi.json?workflowId=GreetingFlow`.

## External jobs

When execution reaches `call`, OrqFlow stores an available job and waits. Worker
pods long-poll by topic. Postgres leases one job to one worker, even when many
pods subscribe to the same topic.

- Delivery is at least once.
- A job keeps the same ID when a lease expires or it is released.
- Complete, fail, extend and release require the current lease token.
- The Go worker client renews active leases and releases work during graceful
  shutdown.
- Return `orqclient.BusinessError{Code: "..."}` to take a declared `on_error`
  route without consuming technical retries.
- Handlers must make side effects idempotent using the job ID.

Worker endpoints:

| Method | Path |
| --- | --- |
| `POST` | `/api/v1/jobs/activate` |
| `POST` | `/api/v1/jobs/{jobId}/complete` |
| `POST` | `/api/v1/jobs/{jobId}/fail` |
| `POST` | `/api/v1/jobs/{jobId}/extend` |
| `POST` | `/api/v1/jobs/{jobId}/release` |

Set `ORQFLOW_WORKER_TOKEN` outside local development. Worker requests then use
`Authorization: Bearer <token>`.

## Correlation and variables

Start a request with an immutable business key in the
`X-OrqFlow-Business-Key` header. Correlate callbacks without an execution ID:

```http
POST /api/v1/messages/decision-received
Content-Type: application/json

{"businessKey":"application-42","payload":{"approved":true}}
```

Exactly one active waiter must match the business key and topic. Zero matches
return not found; ambiguous matches return conflict.

When the entry receiver declares `idempotency_key`, OrqFlow derives the
business key from that payload field. Retrying the same workflow and key
returns the existing request instead of creating a duplicate; an explicit
`X-OrqFlow-Business-Key` must match the derived value.

External cancellation/rejection integrations can update context with optimistic
revision checking:

```http
PATCH /api/v1/requests/{requestId}/variables
Content-Type: application/json

{"expectedRevision":7,"set":{"IsRejected":true}}
```

Interrupt a flat group of steps with a durable timer or condition:

```orq
scope decision {
  block review;
  after P10D -> expired;
  when IsRejected == true -> rejected;
}
```

Scope timers also accept Go durations and context references such as
`${decision_timeout}`. An interrupt cancels scoped jobs before activating its
target.

## Scaling

`ORQFLOW_ROLE` is `all`, `api` or `engine`. Multiple API and engine pods share
Postgres. Business worker pods are separate processes using the jobs API; they
do not run inside OrqFlow.

## Checks

```sh
task fmt
task check
```

Database schema changes stay squashed in
`apps/backend/db/migrations/001_init.sql` until the first public release.
