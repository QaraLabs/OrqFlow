# Getting Started

## Requirements

- Go 1.26.1 or newer
- Node.js with Corepack or a local pnpm install
- pnpm 10.17.0
- go-task 3.x, exposed as `task`
- golangci-lint for `task check`
- gofumpt and gci for `task fmt`

Optional tools:

- Docker with Compose support for the optional local Postgres service
- Python 3 for `examples/orders-mini/run-demo.py`

## First Run

```bash
task setup
task build
task example
```

`task setup` installs only the JS workspace dependencies for `apps/web`. Backend commands use Go directly through the root `Taskfile.yml`.

`task example` asks before overwriting local `.env`, `workflow.orq`, `workflow.yaml`, or `workflow.yml`. Use `task example APPROVE=y` when you intentionally want to reset local runtime files without a prompt.

## Local Runtime

```bash
task init
task serve
```

`task init` creates `.env` and `workflow.orq` in the repository root. Both are local runtime files and are ignored by git.

## Local Modeler

```bash
task modeler
```

The modeler resolves the workflow from `--workflow` or from `ORQFLOW_WORKFLOW_FILE` in the nearest `.env` found by walking upward from the current directory.

## Verification

```bash
task check
task bench
task soak
```

`task check` is the full quality gate. `task bench` measures create-and-complete request throughput for the in-memory workflow service. `task soak` runs the concurrent workflow reliability smoke test.
