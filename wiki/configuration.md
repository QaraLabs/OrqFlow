# Configuration

Runtime configuration lives in `.env`. Create or merge it with:

```bash
task init
```

The same template is committed as `.env.example`.

## Runtime Env Vars

- `ORQFLOW_HTTP_ADDR`: runtime HTTP bind address. Default: `:17400`.
- `ORQFLOW_DATABASE_URL`: Postgres connection string. Default: `postgres://postgres:postgres@localhost:5432/orqflow?sslmode=disable`.
- `ORQFLOW_BACKEND_URL`: backend service base URL used for service cube execution. Default: `http://127.0.0.1:18080`.
- `ORQFLOW_DEPLOY_TOKEN`: optional bearer token for `POST /api/v1/deployments`. When set, deployment requests must send `Authorization: Bearer <token>`.
- `ORQFLOW_LOG_LEVEL`: structured log level. Default: `info`.
- `ORQFLOW_RUNTIME_INTERVAL`: background runner tick interval. Default: `100ms`.
- `ORQFLOW_OPERATOR_CREATE_REQUESTS`: enables operator-console request creation when set to `true`. Default: `false`.

Workflow source is not configured through env. Start the runtime first, then activate a workflow with `orqflow deploy path/to/workflow.orq`, `orqflow deploy --local path/to/workflow.orq`, or `POST /api/v1/deployments`.

## Deploy Client Env Vars

`orqflow deploy` chooses the API URL in this order:

- `--url`
- `ORQFLOW_URL`
- `ORQFLOW_API`
- `http://127.0.0.1:17400`

It chooses the deployment token in this order:

- `--token`
- `ORQFLOW_TOKEN`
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
