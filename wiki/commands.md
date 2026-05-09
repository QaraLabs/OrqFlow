# Commands

The root `Taskfile.yml` is the source of truth. Run `task` or `task --list` to list public commands.

## Public Commands

- `task setup`: install JS workspace dependencies.
- `task generate`: generate sqlc, `go generate` outputs, and example contract code. Run this before development on a fresh checkout and after changing generator inputs.
- `task build`: generate local outputs, then build Go binaries plus web assets.
- `task check`: validate sqlc queries and contracts, run Go tests, run `go vet`, run `golangci-lint`, lint web code, and type-check web code.
- `task test`: generate local outputs, run Go tests, and run web tests.
- `task lint`: generate local outputs, validate sqlc queries and contracts, run Go vet/cached golangci-lint, cached web lint, and cached web type-check.
- `task fmt`: format Go files with gofumpt/gci and web files with Prettier.
- `task test-db`: run Postgres integration tests when `ORQFLOW_TEST_DATABASE_URL` is set.
- `task bench`: run the workflow create-and-complete benchmark.
- `task soak`: run the concurrent workflow reliability smoke test.
- `task dev`: run the web dev server.
- `task demo`: drive the runtime/operator flow and then the version-pinning flow against a running example.
- `task example`: prepare local runtime files and start the example processes; prompts before overwriting `.env`, `workflow.orq`, `workflow.yaml`, or `workflow.yml`.
- `task example APPROVE=y`: reset local runtime files without prompting and start the example processes.
- `task version-demo`: against a running example, create one waiting request, update local `workflow.orq`, wait for a new effective workflow version, and create a second request pinned to that new version.
- `task stop`: stop local OrqFlow runtime, modeler, example receiver, and web dev processes. `task kill` is an alias.
- `task init`: create local `.env` and `workflow.orq` files.
- `task serve`: run the OrqFlow runtime.
- `task modeler`: run the local workflow layout modeler.
- `task validate`: validate a local workflow file.
- `task clean APPROVE=y`: stop local processes, stop local Compose services, and remove local runtime/Postgres/build artifacts.

Internal tasks start with `_` and are intentionally hidden from `task --list`.

## Direct CLIs

`task build` writes binaries to `bin/`. Use the binaries directly for low-level compiler/runtime operations when needed:

```bash
./bin/orqc check --in examples/orders-mini/workflow.orq
./bin/orqc generate --in examples/orders-mini/workflow.orq --out examples/orders-mini/gen
./bin/orqflow serve
```

`orqc generate` writes the native Go package plus a `rpc/` subpackage with protobuf, gRPC, grpc-gateway, and Swagger output. The generation path requires `protoc` and the Go/gRPC/gateway/OpenAPI protobuf plugins on `PATH`.

## Example Session

`task example` copies `.env.example` to `.env`, copies `examples/orders-mini/workflow.orq` to root `workflow.orq`, and starts the example through `npm-run-all2`. If local runtime files already exist, it asks for confirmation before overwriting them. Use `task example APPROVE=y` to skip the prompt. Use `task clean APPROVE=y` first when you want to reset local Postgres data under `.orqflow/postgres`.

The parallel processes are:

- `./bin/orqflow serve`: runtime API, operator UI backend, mock server.
- `go run ./examples/orders-mini`: receiver backend.
- `pnpm --filter @orqflow/web dev`: web UI on `http://localhost:5173`.

The underlying npm scripts are:

```bash
pnpm run example
pnpm run example:runtime
pnpm run example:worker
pnpm run example:versions
pnpm run example:web
```
