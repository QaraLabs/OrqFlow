# Configuration

Local runtime configuration lives in `.env`. Create it with:

```bash
task init
```

## Required Runtime Values

- `ORQFLOW_WORKFLOW_FILE`: workflow source path, usually `workflow.orq`; the runtime publishes a new effective workflow version when this file changes.
- `ORQFLOW_DATABASE_URL`: Postgres connection string. The default local Docker service uses `postgres://postgres:postgres@localhost:5432/orqflow?sslmode=disable`.

## Optional Runtime Values

- `ORQFLOW_HTTP_ADDR`: runtime HTTP bind address.
- `ORQFLOW_OPERATOR_CREATE_REQUESTS`: enables the local operator UI create-request form when set to `true`.
- `ORQFLOW_RECEIVER_BASE_URL`: receiver backend base URL for local examples.

## Local Files

- `.env` is ignored by git.
- root `workflow.orq` is ignored by git.
- `.orqflow/` stores local Postgres/runtime state and is ignored by git.
