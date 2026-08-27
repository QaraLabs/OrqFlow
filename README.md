# OrqFlow

OrqFlow is a developer-first workflow runtime for versioned `.orq` files. It
keeps the useful Camunda execution model—durable waits, external jobs, retries,
incidents, parallel routing, timers and message correlation—without a modeler,
broker, generated transport stack or embedded business-service HTTP server.

## Components

- `orqflow`: Postgres runtime, HTTP API and operator UI.
- `orqc`: contract validation, compatibility checks and Go worker generation.
- `orqlsp`: editor diagnostics for `.orq` files.
- `apps/web`: request, incident and job operations.
- `packages/go/orqclient`: external worker client.

Running requests are pinned to immutable deployment snapshots. Deploying a new
commit affects only new requests.

## Local development

```sh
direnv allow
cp .env.example .env
task setup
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

`task example` starts the backend and Vite frontend, deploys
`examples/quickstart/workflow.orq`, and opens the operator UI at
<http://127.0.0.1:5173>. Run
`task example EXAMPLE=approval` for message correlation and interrupts, or
`task example EXAMPLE=worker` for a leased external job.

Deploy a workflow:

```sh
./bin/orqflow deploy path/to/workflow.orq --local
```

Generate typed Go worker bindings:

```sh
./bin/orqc generate path/to/workflow.orq path/to/gen
```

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
