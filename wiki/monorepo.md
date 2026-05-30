# Monorepo / Architecture

```txt
cmd/orqflow              runtime CLI
cmd/orqc                 .orq compiler CLI
cmd/orqlsp               language server CLI
apps/backend             Go runtime, HTTP API, storage, migrations, modeler server
apps/web                 React operator console and local modeler UI
packages/go/orqcontract  .orq AST, parser, resolver, validation, compatibility
packages/go/orqgen       Go/transport code generator
packages/go/orqlsp       .orq language server implementation
examples/orders-mini     self-contained example workflow, generated code, backend, demo
editors                  editor integrations
editors/tree-sitter-orq  Tree-sitter grammar used by the Zed extension
docs                     technical agent/development notes
wiki                     technical user/developer documentation
```

## Package Ownership

- Go module owns backend/runtime/compiler/generator/migrations/examples.
- pnpm workspace owns only `apps/web` (`@orqflow/web`).
- Root `package.json` forwards quality commands to `task` and owns `npm-run-all2` example process orchestration.
- Backend code is not a JavaScript workspace package.
- Generated outputs are committed.

## Entrypoints

- `cmd/orqflow/main.go` calls `apps/backend.Execute()` and exposes `init`, `serve`, `validate`, `modeler`, and `deploy`.
- `cmd/orqc/main.go` wires `check`, `generate`, and `compatibility`.
- `cmd/orqlsp/main.go` runs the LSP server over stdin/stdout.
- `apps/web/src/main.tsx` routes `/` to the operator console and `/modeler` to the local modeler UI.
- `examples/orders-mini/backend.go` runs the generated receiver/service backend on `:18080` by default.
- `examples/orders-mini/cmd/run-demo/main.go` is the live API demo driver.

## Editor Integrations

- `editors/vscode/orqflow-syntax`: VS Code TextMate grammar and extension bridge for `orqlsp`.
- `editors/zed/orqflow`: Zed language extension, Tree-sitter queries, and Rust/WASM bridge for `orqlsp`.
- `editors/tree-sitter-orq`: Tree-sitter grammar source and generated parser for `.orq` files.

Both editor extensions use `orqlsp` for parser/validator diagnostics, document symbols, and go-to-definition. Zed uses Tree-sitter queries for syntax highlighting; VS Code uses the committed TextMate grammar.

## Backend Boundaries

- `apps/backend/internal/app`: runtime composition, config loading, logger/log buffer, store, executor, role selection, HTTP server, and worker loop.
- `apps/backend/internal/config`: runtime env config, process roles, worker lease tuning, and DB pool caps.
- `apps/backend/internal/database`: Postgres store, migrations, SQLC adapters, execution queue, idempotency registry, advisory locks, encode/decode.
- `apps/backend/internal/httpapi`: HTTP routes, request/response/error models, OpenAPI.
- `apps/backend/internal/runtime`: execution claiming/advancement, service dispatch, receiver-message handling, operator actions, teleport, deployment publication.
- `apps/backend/internal/workflow`: contract-to-runtime graph conversion, source metadata, deployment source loading, payload/context/schema validation, events.
- `apps/backend/internal/modeler`: local-only layout editing server.

## Generation

`task generate` runs:

1. `sqlc generate`
2. contract check and `orqc generate` for `examples/orders-mini/workflow.orq`
3. `go generate ./...`

The example generated output includes native Go code plus `rpc/contract.proto`, `contract.pb.go`, `contract_grpc.pb.go`, `contract.pb.gw.go`, `contract.gateway.yaml`, and `contract.swagger.json`.

See [Contract DSL](./contract-dsl.md) and [Go And Generation](../docs/agents/go-and-generation.md).

## Runtime Docs

Runtime identity, request pinning, execution leases, schema, and deployment atomicity are covered in [Runtime and Storage](./runtime-storage.md). API routes are covered in [Runtime API](./api.md).
