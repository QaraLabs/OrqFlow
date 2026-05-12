# OrqFlow Technical Wiki

This wiki documents the current OrqFlow implementation: explicit deployments, snapshot-pinned runtime execution, Postgres-backed worker leases, generated contract transports, the operator console, and the local modeler.

## Pages

- [Getting Started](./getting-started.md): fresh checkout setup and first local run.
- [Commands](./commands.md): public `Taskfile.yml` commands and direct CLI usage.
- [Configuration](./configuration.md): runtime env vars, deploy client fallbacks, and local Compose Postgres.
- [Runtime API](./api.md): HTTP routes, request/deployment payloads, and standard error codes.
- [Contract DSL](./contract-dsl.md): supported declarations, flow blocks, validation split, imports, generation, and evolution rules.
- [Examples](./examples.md): the `orders-mini` workflow, live example process, and demo driver.
- [Modeler](./modeler.md): local layout editing, source hash conflict behavior, and workflow path resolution.
- [Editor Support](./editors.md): VS Code and Zed extension install, LSP behavior, Tree-sitter grammar, and rebuild commands.
- [Monorepo / Architecture](./monorepo.md): package ownership and entrypoints.
- [Runtime and Storage](./runtime-storage.md): workflow snapshot lifecycle, request pinning, execution leases, service idempotency, deployment atomicity, schema, and indexes.

## Source Of Truth

- Commands: root `Taskfile.yml`.
- Runtime/API behavior: `apps/backend/internal/runtime`, `apps/backend/internal/workflow`, and `apps/backend/internal/httpapi`.
- Storage schema and queries: `apps/backend/db/migrations` and `apps/backend/db/queries`.
- Example workflow: `examples/orders-mini/workflow.orq`.
- Active runtime workflow: deployed by `orqflow deploy` or `POST /api/v1/deployments`.
- Runtime config: `.env`, ignored by git.
- Editor extensions: `editors/vscode/orqflow-syntax`, `editors/zed/orqflow`, and `editors/tree-sitter-orq`.
