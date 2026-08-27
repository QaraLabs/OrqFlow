# Agent Notes

## Commands
- Enter the project shell with `nix develop`; it provides all project tooling without global installs. For one command, use `nix develop -c task <name>`.
- Use the root `Taskfile.yml` as the command source of truth; root `package.json` only forwards commands to `task`.
- `task setup` installs workspace dependencies only. Tools unavailable in the flake must be downloaded to ignored `./bin`, never installed globally.
- Generate local outputs before development on a fresh checkout: `task generate`.
- Full build: `task build` builds `bin/orqflow`, `bin/orqc`, `bin/orqlsp`, and the web app.
- Full verification: `task check` runs `task test` and `task lint`.
- Lint suite: `task lint` runs sqlc vet, `go vet ./...`, web lint, and web type-check.
- Formatting: `task fmt` formats both Go and web files.
- Test suite: `task test` regenerates SQLC, runs `go test ./...`, then `pnpm --filter @orqflow/web test`.
- Run all three bundled workflows in one runtime: `task example`.
- Focused Go test: `go test ./packages/go/orqcontract -run TestName` or the relevant Go package path.
- Focused web checks: `pnpm --filter @orqflow/web lint`, `pnpm --filter @orqflow/web type-check`, `pnpm --filter @orqflow/web test`.
- Keep the public Taskfile surface short. E2e, coverage-report, and smoke recipes are intentionally not public `task --list` commands.
- DB-backed e2e recipe: `task generate`, then `go test -tags=e2e ./apps/backend/internal/app ./apps/backend/internal/database`.
- Coverage report recipe: `task generate`, `mkdir -p .orqflow`, `go test ./... -coverprofile=.orqflow/coverage.out`, then `go tool cover -func=.orqflow/coverage.out`.

## Testing Expectations
- Keep meaningful automated coverage at or above 70% for changed Go packages and web modules. If a package or module is below 70% before a change, do not reduce it further and add targeted coverage around the touched behavior.
- Add or update tests with every behavioral change. Prefer focused unit tests for parser/compiler/runtime edge cases and integration tests for API, storage, migrations, and workflow execution paths.
- Add e2e coverage for user-facing flows that cross process or UI boundaries, including operator console behavior, runtime startup, worker jobs, and CLI workflows.
- Run the narrowest relevant test first while iterating, then run `task test` or `task check` before considering a non-trivial change complete.
- Do not rely on generated code diffs alone as verification; pair generator changes with contract/parser/generator tests and run `task generate`.

## Package Boundaries
- Go module owns runtime, API, compiler, parser, generator, and migrations; there is no backend npm package.
- pnpm workspace contains only `apps/web` (`@orqflow/web`).
- Main entrypoints: `cmd/orqflow` calls `apps/backend.Execute()`; `cmd/orqc` wires the `.orq` compiler CLI directly.
- Web entrypoint is `apps/web/src/main.tsx`; `/` is the workflow console, `/jobs` is the job queue, and `/swagger` is the per-workflow API explorer.

## Architecture And Dependencies
- OrqFlow is a developer-first workflow runtime: `.orq` source, LSP/compiler, generated Go worker bindings, Postgres backend, and operator web UI.
- Service calls use durable pull jobs with expiring leases and fencing tokens. Multiple worker pods may subscribe to one topic; only the current lease token may complete, fail, extend, or release a job.
- Prefer the Go/TypeScript standard libraries, Postgres primitives, and dependencies already present. Mature dependencies are welcome when they materially reduce code or operational risk; `swagger-ui-react` is the reference example.
- Keep CLI flags, `.env` loading, collection helpers, and browser HTTP calls on the standard library/native platform; do not reintroduce Cobra, `lo`, `godotenv`, `caarlos0/env`, or `xior`.
- Do not add a message broker, plugin abstraction, compatibility layer, or transport speculatively.
- Never hard-code workflow, request, execution, or job status values in SQL queries. Bind values from constants in the workflow/service layer. Use ordinary indexes when a parameterized partial-index predicate is impossible.

## Language Rules
- Treat `start`, `call`, `set`, `task`, `wait`, `choose`, `fork`, `join`, `race`, `repeat`, `scope`, and `end` as the primary flow syntax.

## Frontend Rules
- Prefer local shadcn primitives and slot composition (`CardHeader`, `CardContent`, `TabsList`, `TabsTrigger`, `Alert`, `Badge`) over custom styled `div`/button chrome.
- Use `className` mostly for layout and sizing; do not override primitive colors, borders, shadows, or typography unless the app pattern requires it.
- Use local field primitives for labeled inputs instead of raw label/div layout; keep validation on the control with `aria-invalid`.
- Keep route components thin: move bulky headers, panels, and state/action clusters into route-local components or hooks.

## Generated And Local Files
- Generated files are committed. If changing `.orq` parsing/validation/generation, SQL queries, or migrations, run `task generate` before build/test commands and include regenerated output.
- Until the first public release, keep the database schema squashed into `apps/backend/db/migrations/001_init.sql`; do not add incremental migrations.
- `task clean APPROVE=y` stops local processes, stops local Compose services, removes the local Postgres Docker volume, and removes local runtime/build artifacts, including `.env`, `.orqflow`, `bin`, and web `dist`.

## Runtime And Web Quirks
- With the default `ORQFLOW_DATABASE_URL`, the runtime starts the local Compose Postgres service on `:5432`; set that URL to an existing Postgres to skip Compose. The API listens on `:17400`. An empty active-workflow registry is a healthy awaiting-workflow state; there is no default workflow or global runtime-status row.
- A flow's exact, case-sensitive DSL name is its `workflowId`. List active snapshots with `GET /api/v1/workflows`, start requests with raw JSON at `POST /api/v1/workflows/{workflowId}/requests`, and inspect the generated contract at `/swagger` or `GET /api/v1/openapi.json?workflowId={workflowId}`.
- Workflow changes are activated only by deployment events. There is no runtime file watcher and no `ORQFLOW_WORKFLOW_FILE`; each workflow has its own active snapshot, and existing requests stay pinned to the snapshot selected at creation.
- `task example` starts one runtime and the Vite frontend, then deploys quickstart, approval, and worker after backend readiness. The web UI is served on `:5173` at `/`, `/jobs`, and `/swagger`.
- Backend migrations live under `apps/backend/db/migrations`, sqlc query sources live under `apps/backend/db/queries`, and migrations are applied automatically when the store opens.
