# Agent Notes

## Commands
- Use the root `Taskfile.yml` as the command source of truth; root `package.json` forwards quality commands to `task` and owns `npm-run-all2` example process orchestration.
- First setup: `task setup` (`pnpm install` for the JS workspace, plus conditional repo-local VS Code/Zed extension setup when the editor install folders already exist).
- Generate local outputs before development on a fresh checkout: `task generate`.
- Full build: `task build` generates the example contract, builds `bin/orqflow`, `bin/orqc`, and builds the web app.
- Full verification: `task check` runs `task test` and `task lint`.
- Lint suite: `task lint` runs sqlc vet, contract check, `go vet ./...`, cached `golangci-lint run ./...`, cached web lint, and cached web type-check.
- Formatting: `task fmt` formats both Go and web files.
- Test suite: `task test` regenerates contracts, runs `go test ./...`, then `pnpm --filter @orqflow/web test`.
- Focused Go test: `go test ./packages/go/orqcontract -run TestName` or the relevant Go package path.
- Focused web checks: `pnpm --filter @orqflow/web lint`, `pnpm --filter @orqflow/web type-check`, `pnpm --filter @orqflow/web test`.
- Keep the public Taskfile surface short. E2e, coverage-report, and smoke recipes are intentionally not public `task --list` commands.
- DB-backed e2e recipe: `task generate`, then `go test -tags=e2e ./apps/backend/internal/app ./apps/backend/internal/database`.
- Coverage report recipe: `task generate`, `mkdir -p .orqflow`, `go test ./... -coverprofile=.orqflow/coverage.out`, then `go tool cover -func=.orqflow/coverage.out`.
- Example smoke recipe: `bash scripts/example-smoke.sh`.

## Testing Expectations
- Keep meaningful automated coverage at or above 70% for changed Go packages and web modules. If a package or module is below 70% before a change, do not reduce it further and add targeted coverage around the touched behavior.
- Add or update tests with every behavioral change. Prefer focused unit tests for parser/compiler/runtime edge cases and integration tests for API, storage, migrations, and workflow execution paths.
- Add e2e coverage for user-facing flows that cross process or UI boundaries, including operator console behavior, modeler editing, bundled examples, runtime startup, and CLI workflows.
- Run the narrowest relevant test first while iterating, then run `task test` or `task check` before considering a non-trivial change complete.
- Do not rely on generated code diffs alone as verification; pair generator changes with contract/parser/generator tests and run `task generate`.

## Package Boundaries
- Go module owns runtime, API, compiler, parser, generator, migrations, and examples; there is no backend npm package.
- pnpm workspace contains only `apps/web` (`@orqflow/web`).
- Main entrypoints: `cmd/orqflow` calls `apps/backend.Execute()`; `cmd/orqc` wires the `.orq` compiler CLI directly.
- Web entrypoint is `apps/web/src/main.tsx`; routes are `/` for the operator console and `/modeler` for the modeler.

## Language Rules
- Go and generation rules live in [docs/agents/go-and-generation.md](docs/agents/go-and-generation.md).
- Final `.orq` v1 DSL rules live in [docs/agents/orq-v1-dsl.md](docs/agents/orq-v1-dsl.md). Treat `start`, `call`, `task`, `wait`, `choose`, `fork`, `join`, `race`, `repeat`, and `end` as the primary flow syntax in docs and examples.

## Frontend Rules
- Prefer local shadcn primitives and slot composition (`CardHeader`, `CardContent`, `TabsList`, `TabsTrigger`, `Alert`, `Badge`) over custom styled `div`/button chrome.
- Use `className` mostly for layout and sizing; do not override primitive colors, borders, shadows, or typography unless the app pattern requires it.
- Use local field primitives for labeled inputs instead of raw label/div layout; keep validation on the control with `aria-invalid`.
- Keep route components thin: move bulky headers, panels, and state/action clusters into route-local components or hooks.

## Generated And Local Files
- Generated files are committed. If changing `.orq` parsing/validation/generation, SQL queries, migrations, or `examples/orders-mini/workflow.orq`, run `task generate` before build/test commands and include regenerated output.
- The committed workflow source is `examples/orders-mini/workflow.orq`; `.env` and `.orqflow/` are ignored local runtime state created by `task init` or example runs.
- `task example` prepares local `.orqflow`, asks whether to refresh `.env` from `.env.example`, loads `.env.example` defaults for the process, overlays an existing `.env` when present, stops stale local example processes, starts the runtime without an active workflow, then deploys the current local `examples/orders-mini/workflow.orq` content through `orqflow deploy --local`. Answer `n` to leave `.env` unchanged and continue startup. `task example APPROVE=y` refreshes `.env` without a prompt. The actual runtime, deploy command, receiver, and web processes run through `pnpm run example` using `npm-run-all2`.
- `task demo` expects `task example` to be running and exercises the deployed workflow through HTTP API requests.
- `task clean APPROVE=y` stops local processes, stops local Compose services, removes the local Postgres Docker volume, and removes local runtime/build artifacts, including `.env`, `.orqflow`, `bin`, and web `dist`.

## Runtime And Web Quirks
- Default runtime uses the local Compose Postgres volume, API on `:17400`, and backend service handlers from `ORQFLOW_BACKEND_URL`. It starts without an active workflow until `orqflow deploy` or `POST /api/v1/deployments` publishes the first `.orq` workflow.
- Workflow changes are activated only by deployment events. There is no runtime file watcher and no `ORQFLOW_WORKFLOW_FILE`; existing requests stay pinned to their original workflow commit hash.
- `task dev` starts the OrqFlow runtime and Vite web dev server. Vite runs on port `5173` and proxies `/api`, `/healthz`, `/readyz`, and `/metrics` to `http://127.0.0.1:17400`.
- `orqflow modeler` is separate from `task dev`: it edits `.orq` layout blocks through local-only `/api/v1/modeler/*` endpoints and serves on `:17402` by default.
- Backend migrations live under `apps/backend/db/migrations`, sqlc query sources live under `apps/backend/db/queries`, and migrations are applied automatically when the store opens.
