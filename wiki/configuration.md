# Configuration

Runtime configuration lives in `.env`. Create or merge it with:

```bash
task init
```

The same template is committed as `.env.example`.

## Runtime Env Vars

- `ORQFLOW_HTTP_ADDR`: runtime HTTP bind address. Default: `:17400`.
- `ORQFLOW_DATABASE_URL`: Postgres connection string. Default: `postgres://postgres:postgres@localhost:5432/orqflow?sslmode=disable`.
- `ORQFLOW_BACKEND_URL`: default backend service base URL used for service cube execution. Default: `http://127.0.0.1:18080`.
- `ORQFLOW_BACKENDS`: optional JSON object mapping logical backend names from `.orq` `backend = <name>` metadata to service base URLs. Names referenced by the contract are declared in the `.orq` `backends { ... }` block; imported source names can be mapped with entries like `orders = order, legacy_order @default`. `orqflow validate <workflow.orq> --runtime-env` checks that each declared local backend has a configured URL. `default` falls back to `ORQFLOW_BACKEND_URL` when omitted. Example: `{"orders":"http://127.0.0.1:18080","pricing":"http://127.0.0.1:18081"}`.
- `ORQFLOW_CONTROL_TOKEN`: optional bearer token for `/api/v1/operator/*` and `POST /api/v1/deployments`. When unset, local/dev control-plane routes stay open.
- `ORQFLOW_DEPLOY_TOKEN`: legacy deployment-only bearer token for `POST /api/v1/deployments`. It is used only when `ORQFLOW_CONTROL_TOKEN` is unset.
- `ORQFLOW_LOG_LEVEL`: structured log level. Default: `info`.
- `ORQFLOW_ROLE`: runtime role, one of `all`, `api`, or `worker`. Default: `all`; split `api` and `worker` when scaling them independently.
- `ORQFLOW_RUNTIME_INTERVAL`: background runner tick interval. Default: `100ms`.
- `ORQFLOW_WORKER_ID`: optional stable worker id for execution leases. Default: generated process id.
- `ORQFLOW_WORKER_BATCH_SIZE`: max executions claimed per worker tick. Default: `32`.
- `ORQFLOW_WORKER_CONCURRENCY`: configured worker concurrency budget. Default: `4`.
- `ORQFLOW_WORKER_LEASE_TTL`: execution lease duration before another worker can reclaim it. Default: `30s`.
- `ORQFLOW_WORKER_IDLE_POLL_INTERVAL`: idle worker poll interval. Default: `500ms`.
- `ORQFLOW_WORKER_BUSY_POLL_INTERVAL`: busy worker poll interval. Default: `ORQFLOW_RUNTIME_INTERVAL`.
- `ORQFLOW_DB_MAX_CONNS`: optional per-process Postgres pool cap; use it with PgBouncer or many pods to avoid connection exhaustion.
- `ORQFLOW_OPERATOR_CREATE_REQUESTS`: enables operator-console request creation when set to `true`. Default: `false`.

Workflow source is not configured through env. Start the runtime first, then activate a workflow with `orqflow deploy path/to/workflow.orq`, `orqflow deploy --local path/to/workflow.orq`, or `POST /api/v1/deployments`.

Cube and receiver backend names are stored in workflow snapshots as logical names only. Runtime processes resolve those names through `ORQFLOW_BACKENDS`, so the same deployed contract can point to different URLs per environment. If a workflow has no `backends` block and no `backend = ...` assignments, it uses one implicit default backend from `ORQFLOW_BACKEND_URL`.

## Runtime Roles And Scaling

`ORQFLOW_ROLE=all` is the default and is valid for local development or production deployments that want API and worker execution in one process.

Use split roles when scaling independently:

```bash
ORQFLOW_ROLE=api ./bin/orqflow serve
ORQFLOW_ROLE=worker ORQFLOW_WORKER_ID=worker-a ./bin/orqflow serve
```

API processes do not run workflow advancement. Worker processes claim ready executions from Postgres with leases. Multiple workers can run at once; `ORQFLOW_WORKER_LEASE_TTL` controls when abandoned work becomes reclaimable.

For many app instances, set `ORQFLOW_DB_MAX_CONNS` low enough that total app connections stay below the Postgres or PgBouncer capacity. Worker throughput is bounded by worker count, `ORQFLOW_WORKER_BATCH_SIZE`, `ORQFLOW_WORKER_CONCURRENCY`, downstream service capacity, and Postgres write throughput.

## Deploy Client Env Vars

`orqflow deploy` chooses the API URL in this order:

- `--url`
- `ORQFLOW_URL`
- `ORQFLOW_API`
- `http://127.0.0.1:17400`

It chooses the deployment token in this order:

- `--token`
- `ORQFLOW_TOKEN`
- `ORQFLOW_CONTROL_TOKEN`
- `ORQFLOW_DEPLOY_TOKEN`

The example deploy script uses the same `ORQFLOW_URL` / `ORQFLOW_API` fallback behavior and defaults to `http://127.0.0.1:17400`.

## Local Compose Postgres

The committed `docker-compose.yml` defines a `postgres` service on `localhost:5432` with database/user/password `orqflow` / `postgres` / `postgres` as needed by the default URL.

`orqflow serve` can start `docker compose up -d postgres` when the default localhost Postgres URL is unavailable, then waits for migrations to apply. Data lives in the Docker volume `postgres-data`, not in `.orqflow`.

Use:

```bash
task clean APPROVE=y
```

to stop local services and remove the Compose volume plus local runtime/build artifacts.

## Local Files

- `.env`: ignored runtime env file.
- `.orqflow/`: ignored local build/cache/runtime scratch directory.
- `bin/`: ignored local CLI binaries.
- `apps/web/dist`: ignored local web build output.

See [Runtime and Storage](./runtime-storage.md) for persisted runtime tables.
