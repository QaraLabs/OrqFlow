# OrqFlow

OrqFlow is a local-first workflow orchestration monorepo. It contains a Go runtime, a React operator/modeler UI, a language-independent `.orq` contract parser, and generated Go integration code.

## Quick Start

```bash
task setup
task generate
task build
task example APPROVE=y
```

`task setup` installs the JS workspace dependencies. `task generate` should be run before local development on a fresh checkout and after changing SQL, `.orq` contracts, or generator inputs; generated files are committed. Go is built directly through the root `Taskfile.yml`; there is no backend npm package.

## Required Dependencies

- Go 1.26.1 or newer, matching `go.mod`.
- Node.js with Corepack or a local pnpm install.
- pnpm 10.17.0, matching the root `packageManager` field.
- go-task 3.x, exposed as the `task` command.
- sqlc for generated Postgres query code.
- Docker with Compose support for local Postgres.
- golangci-lint for `task lint` and `task check`.
- gofumpt and gci for Go formatting through `task fmt`.
- protoc plus `protoc-gen-go`, `protoc-gen-go-grpc`, `protoc-gen-grpc-gateway`, and `protoc-gen-openapiv2` for generated contract transports.
- git, bash, sort, xargs, sha256sum, mkdir, cp, and rm for the root Taskfile build/cache/cleanup commands.
- lsof or fuser, plus pgrep on Linux, for `task stop` process discovery.

The web formatter, linter, type checker, test runner, and dev server are workspace dependencies installed by `task setup`: Prettier, ESLint, TypeScript, Vitest, Vite, Tailwind/PostCSS tooling, and npm-run-all2.

## Commands

Use the root `Taskfile.yml` as the command source of truth:

```bash
task build              # generate contracts and build Go + web
task check              # run task test and task lint
task test               # generate, Go tests, web tests
task lint               # cached sqlc, contracts, Go, and web lint/type-check
task fmt                # format Go and web files
task generate           # generate sqlc, go generate outputs, and example code
task dev                # web dev server
task serve              # runtime API and operator console
task modeler            # local workflow layout editor
task validate           # validate local workflow.orq
task clean APPROVE=y    # remove local runtime/Postgres/build artifacts
task example APPROVE=y  # recreate and run the bundled example
task demo               # drive runtime, operator, and version-pinning flows
task version-demo       # create pinned requests across two workflow versions
task stop               # stop local OrqFlow processes (alias: task kill)
```

Run `task` or `task --list` for the curated command list.

## Repository Layout

- `cmd/orqflow`: runtime CLI entrypoint.
- `cmd/orqc`: `.orq` contract compiler entrypoint.
- `apps/backend`: Go runtime, HTTP API, persistence, validation, modeler server.
- `apps/web`: React operator console and local modeler UI.
- `packages/go/orqcontract`: `.orq` AST, parser, validator, compatibility checks.
- `packages/go/orqgen`: generated Go SDK/server/types output.
- `packages/go/orqlsp`: `.orq` language server used by editor integrations.
- `editors`: VS Code editor integration for `.orq` files.
- `examples/orders-mini`: self-contained example workflow, generated SDK, and receiver backend.
- `wiki`: compact technical documentation only.

## Example

The committed example lives in `examples/orders-mini`:

- Workflow contract: `examples/orders-mini/workflow.orq`
- Generated Go code: `examples/orders-mini/gen/ordersv1`
- Generated gRPC, HTTP gateway, and Swagger artifacts: `examples/orders-mini/gen/ordersv1/rpc`
- Receiver backend: `examples/orders-mini/backend.go`
- API demo driver: `examples/orders-mini/cmd/run-demo`
- Version pinning demo driver: `examples/orders-mini/cmd/version-demo`

Regenerate it with `task generate`, `task build`, or `task example APPROVE=y`.
After the example is running, `task demo` covers the runtime/operator flow and then runs the version-pinning demo. `task version-demo` can be used alone to create one request that waits on the receiver, update the local root `workflow.orq`, wait for the runtime to publish the next effective version, and create a second request pinned to the new version.

## Local Runtime Files

`task init` creates local `.env` and `workflow.orq` files without overwriting edited files. These files are ignored by git and are the runtime workspace for local development. Postgres data is stored under `.orqflow/postgres`; use `task clean APPROVE=y` when you want to recreate local runtime state from scratch. Run `task generate` after cloning and after changing generator inputs.

## Documentation

Start with `wiki/Home.md`. The wiki intentionally contains only technical setup, structure, command, DSL, API, modeler, and example documentation.

## License

OrqFlow is licensed under the Apache License, Version 2.0. See `LICENSE`.
