# Getting Started

## Requirements

- Go 1.26.1 or newer
- Node.js with Corepack or a local pnpm install
- pnpm 10.17.0
- go-task 3.x, exposed as `task`
- sqlc for generated Postgres query code
- Docker with Compose support for local Postgres
- golangci-lint for `task check`
- gofumpt and gci for `task fmt`

## First Run

```bash
task setup
task generate
task build
task example
```

`task setup` installs only the JS workspace dependencies for `apps/web`. Backend commands use Go directly through the root `Taskfile.yml`.
`task generate` refreshes sqlc and example contract outputs needed by local builds and tests.

`task example` asks before overwriting local `.env`, `workflow.yaml`, or `workflow.yml`. Use `task example APPROVE=y` when you intentionally want to reset local runtime files without a prompt.
Use `task clean APPROVE=y` first when you want to remove local Postgres data and recreate the example from scratch.

## Local Runtime

```bash
task init
task serve
```

`task init` creates `.env` in the repository root. `task serve` starts the runtime without an active workflow. Deploy a committed workflow separately:

```bash
task deploy
```

## Local Modeler

```bash
task modeler
```

The modeler resolves `--workflow` when provided. Without it, the command uses the only tracked `.orq` file in the current git repository; pass `--workflow` when the repository has more than one `.orq` file.

## Verification

```bash
task check
task bench
task soak
```

`task check` is the full quality gate. `task bench` measures create-and-complete request throughput for the in-memory workflow service. `task soak` runs the concurrent workflow reliability smoke test.
