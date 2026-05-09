# Configuration

Local runtime configuration lives in `.env`. Create it with:

```bash
task init
```

## Required Runtime Values

- `ORQFLOW_DATABASE_URL`: Postgres connection string. The default local Docker service uses `postgres://postgres:postgres@localhost:5432/orqflow?sslmode=disable`.

## Optional Runtime Values

- `ORQFLOW_HTTP_ADDR`: runtime HTTP bind address.
- `ORQFLOW_BACKEND_URL`: backend base URL for service task execution, for example `http://127.0.0.1:18080` in the bundled example.
- `ORQFLOW_DEPLOY_TOKEN`: bearer token required by `POST /api/v1/deployments` when set.
- `ORQFLOW_OPERATOR_CREATE_REQUESTS`: enables the local operator UI create-request form when set to `true`.

Workflow source is not configured through `.env`. Start the runtime first, then activate a committed `.orq` file with `orqflow deploy path/to/workflow.orq` or local content with `orqflow deploy --local path/to/workflow.orq`.

## Local Files

- `.env` is ignored by git.
- `.orqflow/` stores local Postgres/runtime state and is ignored by git.
