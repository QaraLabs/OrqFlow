# Testing workflows

Test a workflow at the same boundaries where OrqFlow executes it: validate the
definition, exercise runtime behavior, then verify the external worker contract.

## Validate a definition

```sh
task build
./bin/orqflow validate workflow.orq.json
./bin/orqc check workflow.orq.json
```

`orqflow validate` checks a deployable runtime source; `orqc check` validates a
native graph or `.orq` contract. For BPMN, import with a report and inspect
which source elements were accounted for before testing the resulting graph:

```sh
./bin/orqc import-bpmn process.bpmn workflow.orq.json --report import.json
./bin/orqc check workflow.orq.json
```

## Exercise end-to-end behavior

Deploy to a test runtime, start representative inputs, and exercise the
messages, jobs, timers and manual tasks that determine route outcomes. Include
business outcomes as well as technical failures and retries. For BPMN
migrations, compare representative cases against the source engine and include
subprocess and boundary-event paths used by the process.

OrqFlow's automated tests cover implemented runtime and importer behavior.
They do not establish that an arbitrary BPMN model or untested business handler
is equivalent to a source installation. See the [Camunda migration scope](bpmn.md)
for the input corpus and explicit support limits.

### Camunda 7.24 reference comparison

The reference harness deploys each synthetic BPMN fixture into Camunda 7.24 and
the OrqFlow runtime, feeds both engines the same controlled worker results,
messages and timer advances, and compares their externally observable waiting
markings and process completion. It also checks variable-driven conditional
catch reevaluation and parallel join loop re-entry. This is sampled differential
evidence for those fixtures and scenarios, not certification of all routes or
all Camunda processes.

Use a disposable PostgreSQL database. The script downloads the pinned official
Camunda 7.24 archive, verifies its checksum, starts the reference engine with
automatic job execution disabled, runs the tests, and shuts Camunda down:

```sh
ORQFLOW_TEST_DATABASE_URL='postgres://user:password@127.0.0.1:5432/orqflow_test?sslmode=disable' \
  nix develop -c bash tools/verification/camunda.sh
```

The script uses `bin/camunda-reference` for the downloaded distribution and
`.orqflow` for its H2 data and logs. Java 21 is available in `nix develop`. It
stops with an error if port `18080` already serves Camunda. To test against an
already running reference engine, set `ORQFLOW_CAMUNDA_URL` to its
`/engine-rest` base and run:

```sh
ORQFLOW_TEST_DATABASE_URL='postgres://user:password@127.0.0.1:5432/orqflow_test?sslmode=disable' \
ORQFLOW_CAMUNDA_URL=http://127.0.0.1:18080/engine-rest \
  nix develop -c go test ./apps/backend/internal/app -run '^TestCamunda' -count=1 -timeout=15m -v
```

### Browser acceptance

The browser script starts a local API/engine and migration worker, then runs
the Playwright acceptance scenarios against that system. It needs a disposable
Postgres database and free API port `17410`. Install dependencies and build the
runtime/web bundle first:

```sh
task setup
task generate
task build
ORQFLOW_DATABASE_URL='postgres://user:password@127.0.0.1:5432/orqflow_browser?sslmode=disable' \
  nix develop -c bash tools/verification/browser.sh
```

The script serves the built web bundle from the runtime, writes service logs
under `.orqflow/`, uses browser tooling under `bin/playwright`, and cleans up
the runtime and worker when the test exits. Playwright is configured to use the
Chromium executable provided by the Nix shell and records video and traces for
acceptance tests. Browser scenarios write screenshots and walkthrough
recordings to the ignored `.orqflow/evidence/` directory.

## Continuous integration

Run `bash tools/verification/security.sh` inside `nix develop` to check Go,
Node and editor dependencies. CI runs the same checks; see
[dependency security](security-checks.md) for the scope and current results.

The [check workflow](../.github/workflows/check.yml) runs setup and generation,
checks that generated output is current, then runs `task check`. It also runs
race-enabled Go integration tests, the Camunda reference comparison, the full
build and browser acceptance scenarios. Its Postgres service and credentials
are ephemeral to the CI job. CI publishes a `verification-evidence` artifact
with browser screenshots, Playwright traces/videos, coverage output, and the
runtime/Camunda logs to inspect a failing or passing run.

### Coverage gates

The Go gate measures all packages together, including generated files, command
entrypoints and examples. It enables PostgreSQL integration tests and the race
detector, then requires at least 95% statement coverage without package
exclusions:

```sh
ORQFLOW_TEST_DATABASE_URL='postgres://user:password@127.0.0.1:5432/orqflow_test?sslmode=disable' \
  nix develop -c bash tools/verification/coverage.sh
```

The raw profile and per-function report are saved as `.orqflow/coverage.out`
and `.orqflow/coverage-functions.txt`. Coverage from an integration test counts
for the production packages it exercises. `go test ./... -cover` by itself
reports only each package's own tests and skips the tagged database suite, so
its percentages are not the same measurement.

The web test command includes all `src` TypeScript files and requires 95% for
statements and lines. Branch and function coverage are also reported. Coverage
measures exercised code; the differential and browser acceptance tests provide
separate evidence for process behavior and the operator experience.

## Test Go workers

The Go client testkit models the worker HTTP lease, fencing, cancellation and
redelivery contract for handlers. It is useful for worker logic tests, but it
does not emulate Postgres runtime durability. Keep integration tests against a
real test runtime for persistence and workflow behavior.

The typed migration example can be exercised with:

```sh
go test ./packages/go/orqclient ./packages/go/orqtest ./packages/go/orqgen ./cmd/orqc ./examples/typed-migration/...
go test -race ./packages/go/orqclient ./packages/go/orqtest ./packages/go/orqgen ./cmd/orqc ./examples/typed-migration/...
```

See [Go SDK](go-sdk.md) and [typed bindings](typed-bindings.md) for generation
and testkit details.

## Run repository checks

From the project Nix shell:

```sh
nix develop
task test
task lint
```

`task check` runs both. `task generate` is required before checks when changing
generated contracts, SQL queries or importer outputs.
