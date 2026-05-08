# Agent Notes

## Commands
- Use the root `Taskfile.yml` as the command source of truth; root `package.json` forwards quality commands to `task` and owns `npm-run-all2` example process orchestration.
- First setup: `task setup` (`pnpm install` for the JS workspace only).
- Full build: `task build` generates the example contract, builds `bin/orqflow`, `bin/orqc`, and builds the web app.
- Full verification: `task check` runs contract check, `go test ./...`, `go vet ./...`, `golangci-lint run ./...`, web lint, and web type-check.
- Test suite: `task test` regenerates contracts, runs `go test ./...`, then `pnpm --filter @orqflow/web test`.
- Focused Go test: `go test ./packages/go/orqcontract -run TestName` or the relevant Go package path.
- Focused web checks: `pnpm --filter @orqflow/web lint`, `pnpm --filter @orqflow/web type-check`, `pnpm --filter @orqflow/web test`.

## Testing Expectations
- Keep meaningful automated coverage at or above 70% for changed Go packages and web modules. If a package or module is below 70% before a change, do not reduce it further and add targeted coverage around the touched behavior.
- Add or update tests with every behavioral change. Prefer focused unit tests for parser/compiler/runtime edge cases and integration tests for API, storage, migrations, and workflow execution paths.
- Add e2e coverage for user-facing flows that cross process or UI boundaries, including operator console behavior, modeler editing, bundled examples, runtime startup, and CLI workflows.
- Run the narrowest relevant test first while iterating, then run `task test` or `task check` before considering a non-trivial change complete.
- Do not rely on generated code diffs alone as verification; pair generator changes with contract/parser/generator tests and regenerate committed output when needed.

## Package Boundaries
- Go module owns runtime, API, compiler, parser, generator, migrations, and examples; there is no backend npm package.
- pnpm workspace contains only `apps/web` (`@orqflow/web`).
- Main entrypoints: `cmd/orqflow` calls `apps/backend.Execute()`; `cmd/orqc` wires the `.orq` compiler CLI directly.
- Web entrypoint is `apps/web/src/main.tsx`; routes are `/` for the operator console and `/modeler` for the modeler.

## Generated And Local Files
- `examples/orders-mini/gen/ordersv1` is committed generated Go code. If changing `.orq` parsing/validation/generation or `examples/orders-mini/workflow.orq`, run `task build` and include regenerated output.
- The committed workflow source is `examples/orders-mini/workflow.orq`; root `workflow.orq`, `.env`, and `.orqflow/` are ignored local runtime state created by `task init` or `task example APPROVE=y`.
- `task example` prepares local `.env`, root `workflow.orq`, and `.orqflow`; it prompts before overwriting existing `.env`, `workflow.orq`, `workflow.yaml`, or `workflow.yml`. `task example APPROVE=y` skips the prompt. The actual runtime, receiver, and web processes run through `pnpm run example` using `npm-run-all2`.
- `task demo` expects `task example APPROVE=y` to be running and includes the version-pinning scenario. `task version-demo` runs only that portion: one waiting request, local root `workflow.orq` update, new effective workflow version, and a second request pinned to the new version.
- `task stop` stops local OrqFlow runtime, modeler, example receiver, and web dev processes; `task kill` is an alias.
- `task clean APPROVE=y` removes local runtime/build artifacts, including `.env`, root `workflow.*`, SQLite/db files, `bin`, and web `dist`.

## Runtime And Web Quirks
- Default local runtime uses SQLite at `.orqflow/orqflow.sqlite`, API on `:17400`, mock server on `:17401`, and `ORQFLOW_WORKFLOW_FILE=workflow.orq`.
- The runtime refreshes `ORQFLOW_WORKFLOW_FILE` on `ORQFLOW_WATCH_INTERVAL` and advances active requests on `ORQFLOW_RUNTIME_INTERVAL`; existing requests stay pinned to their original `request.WorkflowVersion`.
- Postgres is optional; `task serve` can start Docker Compose service `postgres` only when local config uses `ORQFLOW_STORAGE_DRIVER=postgres`.
- Web dev server is `task dev` / Vite on port `5173`; Vite proxies `/api`, `/healthz`, `/readyz`, and `/metrics` to `http://127.0.0.1:17400`.
- `task modeler` is separate from `task serve`: it edits `.orq` layout blocks through local-only `/api/v1/modeler/*` endpoints and serves on `:17402` by default.
- Backend migrations live under `apps/backend/db/migrations/{sqlite,postgres}` and are applied automatically when the store opens.
