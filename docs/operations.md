# Operations

## Runtime and database

OrqFlow stores workflow snapshots, requests, variables, executions, events,
tasks and jobs in Postgres. Set `ORQFLOW_DATABASE_URL` to a shared Postgres
connection string. Without an external URL, the default local configuration may
start the repository's Compose Postgres service. Database migrations are applied
when the store opens.

Run one process for development, or separate API and engine roles that share
the same database:

```sh
./bin/orqflow serve --role all
./bin/orqflow serve --role api
./bin/orqflow serve --role engine
```

The default HTTP address is `:17400`; override it with `ORQFLOW_HTTP_ADDR`.
Health endpoints are `/healthz` and `/readyz`; `/metrics` provides the runtime
health metric. An empty active-workflow registry is a healthy awaiting-workflow
state.

## Authentication

Use separate credentials for operators, deployments and workers where practical:

| Environment variable | Protects |
| --- | --- |
| `ORQFLOW_CONTROL_TOKEN` | Operator API, and deployment API when configured. |
| `ORQFLOW_DEPLOY_TOKEN` | Deployment API when no control token is set. |
| `ORQFLOW_WORKER_TOKEN` | External worker job endpoints. |

Clients send tokens as `Authorization: Bearer <token>`. Do not expose tokens in
browser URLs or commit them to workflow source. The `/swagger` UI is an API
explorer, not an authorization boundary.

## Worker delivery and recovery

Workers receive expiring leases and fencing tokens. Delivery is at least once:
the same job may be offered again after a release, timeout or process failure.
Complete, fail, extend and release operations must include the current lease
token. Workers should make downstream effects idempotent using the stable job
ID. Scale worker processes independently from the OrqFlow API and engine.

Use PostgreSQL backups and restore procedures appropriate to the durability
requirements of requests and queued work. Restoring the database restores the
runtime's recorded state; it cannot roll back side effects already committed by
external workers.

## Deployment

Build the binaries and web app with `task build`. For a local workflow, deploy
the file contents directly with `--local`:

```sh
./bin/orqflow deploy workflow.orq.json --local
```

For a shared environment, deploy from a clean committed source so deployment
provenance can be recorded. The active snapshot changes only after successful
validation and deployment. Existing requests remain pinned to their original
snapshot unless explicitly migrated.

## Useful checks

```sh
curl -fsS http://127.0.0.1:17400/healthz
curl -fsS http://127.0.0.1:17400/readyz
curl -fsS http://127.0.0.1:17400/api/v1/workflows
task check
```

Read [architecture](architecture.md) for persistence and lease guarantees and
the [complete guide](guide.md) for configuration defaults and API payloads.
