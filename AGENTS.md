# Agent Notes

## Commands
- Enter the project shell with `nix develop`; it provides all project tooling without global installs. For one command, use `nix develop -c task <name>`.
- Use the root `Taskfile.yml` as the command source of truth; root `package.json` only forwards commands to `task`.
- `task setup` installs workspace dependencies only. Tools unavailable in the flake must be downloaded to ignored `./bin`, never installed globally.
- Generate local outputs before development on a fresh checkout: `task generate`.
- Full build: `task build` builds `bin/orqflow`, `bin/orqc`, `bin/orqlsp`, and the web app.
- Full verification: `task check` runs `task test` and `task lint`.
- Lint suite: `task lint` runs sqlc vet, `go vet ./...`, golangci-lint, web lint, and web type-check.
- Formatting: `task fmt` formats both Go and web files.
- Test suite: `task test` runs `go test ./...`, then `pnpm --filter @orqflow/web test`.
- Run all four bundled workflows in one runtime: `task example`.
- Focused Go test: `go test ./packages/go/orqcontract -run TestName` or the relevant Go package path.
- Focused web checks: `pnpm --filter @orqflow/web lint`, `pnpm --filter @orqflow/web type-check`, `pnpm --filter @orqflow/web test`.
- Keep the public Taskfile surface short. Coverage-report and smoke recipes are intentionally not public `task --list` commands.
- Coverage gate: set `ORQFLOW_TEST_DATABASE_URL` to a disposable Postgres database, then run `bash tools/verification/coverage.sh` in the Nix shell. It includes all Go packages, generated code and examples, tagged integration tests, and the race detector.

## Testing Expectations
- Keep aggregate Go statement coverage and web statement/line coverage at or above 95%. Do not exclude production modules or generated code to satisfy the gate; add meaningful behavioral and failure-path tests.
- Add or update tests with every behavioral change. Prefer focused unit tests for parser/compiler/runtime edge cases and integration tests for API, storage, migrations, and workflow execution paths.
- Run the narrowest relevant test first while iterating, then run `task test` or `task check` before considering a non-trivial change complete.
- Do not rely on generated code diffs alone as verification; pair generator changes with contract/parser/generator tests and run `task generate`.

## Package Boundaries
- Go module owns runtime, API, compiler, parser, generator, and migrations; there is no backend npm package.
- pnpm workspace contains only `apps/web` (`@orqflow/web`).
- Main entrypoints: `cmd/orqflow` calls `apps/backend.Execute()`; `cmd/orqc` wires the `.orq` compiler CLI directly.
- Web entrypoint is `apps/web/src/main.tsx`; `/` is the workflow console, `/jobs` is the job queue, `/modeler` edits graph drafts, and `/swagger` is the per-workflow API explorer.

## Architecture And Dependencies
- OrqFlow is a developer-first workflow runtime: `.orq` source, LSP/compiler, generated Go worker bindings, Postgres backend, and operator web UI.
- Native `.orq.json` graphs and supported Camunda BPMN use `packages/go/orqgraph`, `orqbpmn`, and `orqexpr`; `orqc import-bpmn` preserves source IDs and emits an element-accounting report. Never silently drop executable BPMN semantics.
- Native graph identity is a semantic hash: exclude display geometry/text, retain outgoing edge order and executable properties. Keep imported BPMN token/scoping semantics separate from the typed DSL's flat scopes.
- Immutable snapshot identity covers the complete deployed definition, including presentation. Semantic comparison and snapshot identity serve different purposes; a diagram edit must never overwrite a pinned snapshot.
- Service calls use durable pull jobs with expiring leases and fencing tokens. Multiple worker pods may subscribe to one topic; only the current lease token may complete, fail, extend, or release a job.
- Prefer the Go/TypeScript standard libraries, Postgres primitives, and dependencies already present. Mature dependencies are welcome when they materially reduce code or operational risk; `swagger-ui-react` is the reference example.
- Use Cobra for the `orqflow` and `orqc` command trees and flags. Keep `.env` loading, collection helpers, and browser HTTP calls on the standard library/native platform; do not reintroduce `lo`, `godotenv`, `caarlos0/env`, or `xior`.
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
- `task clean APPROVE=y` stops the local Compose services, removes the local Postgres Docker volume, and removes local runtime/build artifacts, including `.env`, `.orqflow`, `bin`, and web `dist`. It does not remove orphaned Compose services.

## Runtime And Web Quirks
- With the default `ORQFLOW_DATABASE_URL`, the runtime starts the local Compose Postgres service on `:5432`; set that URL to an existing Postgres to skip Compose. The API listens on `:17400`. An empty active-workflow registry is a healthy awaiting-workflow state; there is no default workflow or global runtime-status row.
- A flow's exact, case-sensitive DSL name or BPMN process ID is its `workflowId`. List active snapshots with `GET /api/v1/workflows`, start requests with raw JSON at `POST /api/v1/workflows/{workflowId}/requests`, and inspect the generated contract at `/swagger` or `GET /api/v1/openapi.json?workflowId={workflowId}`.
- Workflow changes are activated only by deployment events. There is no runtime file watcher and no `ORQFLOW_WORKFLOW_FILE`; each workflow has its own active snapshot, and existing requests stay pinned to the snapshot selected at creation.
- `task example` starts one runtime and the Vite frontend, then deploys quickstart, approval, worker, and the imported order graph after backend readiness. Both example workers start alongside it. The web UI is served on `:5173` at `/`, `/jobs`, `/modeler`, and `/swagger`.
- Backend migrations live under `apps/backend/db/migrations`, sqlc query sources live under `apps/backend/db/queries`, and migrations are applied automatically when the store opens.
