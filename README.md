# OrqFlow

OrqFlow is a local-first workflow runtime for `.orq` contracts. It combines a Go compiler/generator, a Postgres-backed runtime, an operator console, a local layout modeler, and CLI tools for validating, generating, serving, and deploying workflows.

## What OrqFlow Is

An `.orq` file is the durable contract for a workflow system: domain types, receivers, service cubes, flow graph, retry/error policy, and modeler layout. OrqFlow compiles that contract into generated Go integration code and runtime graph metadata, then runs requests against explicitly deployed workflow snapshots.

The runtime starts without an active workflow, waits for a deployment event, and pins every request to the workflow snapshot that was active when the request was created.

## Current Architecture

- `.orq` contract: parsed and validated by `packages/go/orqcontract`.
- Compiler/generator: `cmd/orqc` and `packages/go/orqgen` generate native Go types, JSON HTTP helpers, protobuf/gRPC, grpc-gateway, and Swagger artifacts.
- Runtime: `apps/backend/internal/runtime` advances leased workflow executions, handles service dispatch, receiver messages, timers, retries, incidents, operator actions, and teleport.
- Postgres storage: migrations and SQLC queries under `apps/backend/db` persist requests, execution leases, idempotent service-call results, events, workflow snapshots, runtime state, and deployment audit rows.
- Operator console: `apps/web` renders the active graph, request tokens, request search/details, runtime stream, logs, topics, create-request controls, and operator actions.
- Modeler: `orqflow modeler` runs a separate local-only server that edits `.orq` layout blocks on disk.
- CLI: `orqflow` serves/deploys/models/validates runtime workflows, `orqc` validates/generates contracts, and `orqlsp` powers editor support.
- Editor extensions: `editors/vscode/orqflow-syntax` and `editors/zed/orqflow` provide `.orq` highlighting and LSP-backed diagnostics/navigation.

See [Monorepo / Architecture](./wiki/monorepo.md) and [Runtime and Storage](./wiki/runtime-storage.md) for package and persistence details.

## Quick Start

```bash
task setup
task generate
task build
task check
task example
task demo
```

`task setup` installs the JS workspace dependencies for `apps/web`, symlinks the repo-local VS Code/Zed extensions when the editor extension install folders already exist on the system, and rebuilds the local Zed grammar artifact. Go packages are built directly by the root `Taskfile.yml`; backend code is not a JavaScript workspace package.

`task generate` refreshes SQLC output, Go generate outputs, and the committed example contract artifacts. Run it after changing SQL queries/migrations, `.orq` parsing/validation/generation, or `examples/orders-mini/workflow.orq`.

`task example` creates local `.orqflow` state, asks whether to refresh `.env` from `.env.example`, loads `.env.example` defaults for the process, overlays an existing `.env` when present, stops stale local processes, validates `examples/orders-mini/workflow.orq` plus runtime backend env, starts the runtime, deploys the current local workflow through `orqflow deploy --local`, starts the receiver backend, and starts the web UI. Answer `n` to leave `.env` unchanged and continue startup. Use `task example APPROVE=y` when you want to refresh `.env` without a prompt. After it is running, `task demo` drives the live API and operator flow.

## Runtime Model

- `orqflow serve` bootstraps the runtime store. By default it runs `ORQFLOW_ROLE=all`, which serves the HTTP API and starts worker execution in the same process.
- `orqflow serve --role api` runs only the HTTP API. `orqflow serve --role worker` runs only the worker loop. Use split roles when scaling API and execution capacity independently.
- A fresh runtime has no active workflow. `/readyz` can report `awaiting_workflow`, and request creation fails until deployment.
- Workflows activate only through `orqflow deploy` or `POST /api/v1/deployments`.
- Workflow source is not loaded from a local env var or startup file.
- New requests use the active snapshot at creation time.
- Existing requests advance with their stored `workflowSnapshotId`, so later deployments do not silently move in-flight work to a new graph.
- Worker instances claim executable rows from Postgres with `FOR UPDATE SKIP LOCKED`. Each execution has a lease owner and lease expiry, so many workers can run concurrently without all of them scanning the same active requests.
- Service task dispatch resolves each cube's logical backend name through `ORQFLOW_BACKENDS`, then posts to `/services/{topic}`. Contracts declare named service pools with `backends { orders @default; pricing }`; imported backend names can be mapped with `backends { orders = order, legacy_order @default; pricing }`. Workflows without a `backends` block and without `backend = ...` use one implicit default backend from `ORQFLOW_BACKEND_URL`. `task example` preflight validates both the `.orq` file and runtime environment before starting processes. Dispatch is guarded by a `requestId:executionId:blockId` idempotency key. The runtime records service-call results and sends the same key as the `Idempotency-Key` HTTP header.
- Flow control uses final v1 blocks: `choose` for ordered routing, `choose mode many` for conditional fan-out, `fork` for unconditional fan-out, `join` for branch convergence, `race` for first-completed cases, `repeat` for bounded cycles, and `end ok|failure|cancel` for request outcomes.

## Scaling Model

OrqFlow uses Postgres as the coordination layer. Horizontal scaling means adding more API and worker processes against the same database, not adding an in-memory leader.

- API replicas are stateless and can be scaled behind a load balancer.
- Worker replicas scale through Postgres execution leases; expired leases are reclaimable by another worker.
- `ORQFLOW_DB_MAX_CONNS` caps each process pool so many pods do not exhaust Postgres connections.
- Deployment activation and migration application use Postgres advisory locks.
- The hot execution-queue indexes are covered by Postgres e2e tests with `EXPLAIN (ANALYZE, BUFFERS)`.

## Identity Model

OrqFlow keeps two related identifiers:

- `snapshotId`: internal runtime identity and request pin. It is derived from the source graph hash and stored on requests as `workflowSnapshotId`.
- `commitHash` / `shortCommitHash`: user-facing deployment/source identity shown by the CLI, API, and operator UI.

Git deployments use the real commit hash from the deployed repository. Local deployments use `local:<hash>` from the posted file content. Multi-file resolved contracts can use `graph:<hash>` when the source graph, not one git commit, is the best display identity. Short hashes keep the prefix and first eight hash characters, for example `local:abcd1234`.

## Verification Matrix

- Fast tests: `task test`
- Lint/type checks: `task lint`
- Full quality gate: `task check`
- Release gate: `task release-check`
- Full build: `task build`
- Runtime and web dev loop: `task dev`
- Live example: `task clean APPROVE=y`, `task example APPROVE=y`, `task demo`, `task clean APPROVE=y`

## Release Surface

`docker build -t orqflow:pre-v1 .` builds one release image with the Go runtime, API, worker, operator console assets, and modeler UI assets.
The default command is `orqflow serve`; the same image can run modeler workflows with `orqflow modeler --workflow path/to/workflow.orq --addr :17402`.

## Editor Support

Build the language server first:

```bash
task build
```

Zed local install on Linux:

```bash
mkdir -p ~/.local/share/zed/extensions/installed
ln -sfn "$PWD/editors/zed/orqflow" ~/.local/share/zed/extensions/installed/orqflow
```

The Zed extension uses Tree-sitter highlighting and starts `./bin/orqlsp` from the opened worktree. Run `task build` first.

VS Code local development:

```bash
code --extensionDevelopmentPath="$PWD/editors/vscode/orqflow-syntax" "$PWD"
```

If the VS Code workspace does not have `bin/orqlsp`, set `orqflow.lsp.path` to an absolute executable path.

See [Editor Support](./wiki/editors.md) for extension development, rebuild, and troubleshooting commands.

## Required Dependencies

- Go 1.26.1 or newer, matching `go.mod`.
- Node.js >=25 with Corepack or a local pnpm install.
- pnpm >=11.
- go-task 3.x, exposed as `task`.
- sqlc for generated Postgres query code.
- Docker with Compose support for local Postgres.
- golangci-lint for `task lint` and `task check`.
- gofumpt and gci for Go formatting through `task fmt`.
- protoc plus `protoc-gen-go`, `protoc-gen-go-grpc`, `protoc-gen-grpc-gateway`, and `protoc-gen-openapiv2` for generated contract transports.
- git, bash, sort, xargs, sha256sum, mkdir, cp, and rm for Taskfile build/cache/cleanup commands.
- lsof or fuser, plus pgrep on Linux, for local process cleanup.

The root `package.json` is the JS toolchain source of truth for Node/pnpm compatibility via `engines` and `packageManager`, currently `pnpm@11.0.0`.

Optional editor-extension development dependencies:

- Nix with direnv for the repo dev shell.
- cargo-component for Zed Rust/WASM extension components.
- tree-sitter CLI for regenerating and testing `editors/tree-sitter-orq`.

## Documentation

- [Getting Started](./wiki/getting-started.md)
- [Commands](./wiki/commands.md)
- [Configuration](./wiki/configuration.md)
- [Runtime API](./wiki/api.md)
- [Contract DSL](./wiki/contract-dsl.md)
- [Examples](./wiki/examples.md)
- [Modeler](./wiki/modeler.md)
- [Editor Support](./wiki/editors.md)
- [Monorepo / Architecture](./wiki/monorepo.md)
- [Runtime and Storage](./wiki/runtime-storage.md)

## License

OrqFlow is licensed under the Apache License, Version 2.0. See `LICENSE`.
