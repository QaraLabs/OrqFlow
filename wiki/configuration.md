# Configuration

Local runtime configuration lives in `.env`. Create it with:

```bash
task init
```

## Required Runtime Values

- `ORQFLOW_WORKFLOW_FILE`: workflow source path, usually `workflow.orq`.
- `ORQFLOW_STORAGE_DRIVER`: `sqlite` or `postgres`.
- `ORQFLOW_SQLITE_PATH`: SQLite database path when using SQLite.

## Optional Runtime Values

- `ORQFLOW_HTTP_ADDR`: runtime HTTP bind address.
- `ORQFLOW_RECEIVER_BASE_URL`: receiver backend base URL for local examples.
- Postgres connection fields when `ORQFLOW_STORAGE_DRIVER=postgres`.

## Local Files

- `.env` is ignored by git.
- root `workflow.orq` is ignored by git.
- `.orqflow/` stores local SQLite runtime state and is ignored by git.
