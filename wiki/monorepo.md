# Monorepo Structure

```txt
cmd/orqflow              runtime CLI
cmd/orqc                 .orq compiler CLI
apps/backend             Go runtime, API, persistence, modeler server
apps/web                 React operator console and local modeler
packages/go/orqcontract  .orq AST, parser, validation, compatibility
packages/go/orqgen       Go code generator
examples/orders-mini     self-contained example workflow and receiver
wiki                     technical documentation
```

## Package Managers

- Go modules own all backend/runtime/compiler code.
- pnpm owns only `apps/web`.
- There is no `apps/backend/package.json` and no backend npm workspace package.
- Root `package.json` is only a thin pnpm metadata bridge; `Taskfile.yml` remains the command source of truth.

## Examples

Examples should be self-contained. A workflow, generated package, backend, and README should live under the same `examples/<name>` directory unless there is a strong reason to share code.
