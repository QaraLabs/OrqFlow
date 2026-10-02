# Verification evidence

This index summarizes reproducible runtime, operator, and migration checks. Browser screenshots and recordings are generated on demand into the ignored `.orqflow/evidence/` directory; Playwright videos, traces, and failure context remain under `.orqflow/playwright/`. No captured media is stored in the repository.

## Automated measurements

Generation is reproducible; formatting, the complete test/lint suite, the
production build and race-enabled PostgreSQL tests pass. The dependency refresh
also passes [all repository dependency audits](../security-checks.md).

| Measurement | Result |
| --- | ---: |
| Go statements, including generated code, entrypoints and examples | 95.2105% (10337/10857) |
| Web unit/component/hook tests | 158 passed across 26 files |
| Web statements | 95.15% (1769/1859) |
| Web lines | 95.21% (1691/1776) |
| Web branches | 88.63% (1380/1557) |
| Web functions | 96.57% (649/672) |
| Live Chromium acceptance scenarios | 5 passed (42.5 seconds) |

The manual guide's two versioned graphs were also exercised through the live
API: deployment, snapshot pinning, migration, early message publication,
assignment and task completion all passed. Container builds passed for
`linux/amd64` and `linux/arm64`. Both macOS dev-shell configurations evaluate;
native execution on macOS and Windows/WSL was not tested on this Linux host.

These are aggregate measurements without coverage exclusions. The
[per-package report](coverage.md) includes lower-covered entrypoint wrappers,
examples and generated packages. The [UI review](ui-review.md) describes visual
defects found and fixed during browser acceptance.

## Operator and workflow scenarios

The browser acceptance flows run against the real API, PostgreSQL, and generated workers. They exercise:

| Scenario | Coverage |
| --- | --- |
| Imported order flow | BPMN geometry, nested subprocess, parallel workers, correlated approval, completion, and a business-error boundary |
| Version operations | Definition comparison, migration preview, snapshot pinning, early messages, and human-task completion |
| Incident recovery | Failed external work, recovery, restart, and fencing of the old worker lease |
| Visual review | Console, jobs, API reference, request dialogs, responsive navigation, and modeler usability at desktop and mobile viewports |
| Modeler lifecycle | Native workflow creation and completion, BPMN import, property edits, JSON round trip, scope preservation, validation, and deployment |

The focused browser sources are in [`apps/web/e2e/`](../../apps/web/e2e/). Test screenshots and walkthrough recordings are retained locally for review or uploaded by CI, but are not checked in.

## Camunda 7 reference behavior

The importer accounts for every executable node and sequence flow in the two synthetic reference process definitions:

| Fixture | Nodes | Sequence flows |
| --- | ---: | ---: |
| `process_a` | 264 | 347 |
| `process_b` | 113 | 134 |
| Total | 377 | 481 |

The local Camunda 7.24 differential run on 2026-10-02 passed **67 cases** with **795 matched external interactions**. It includes 32 input profiles per reference process, two conditional-catch cases, and a parallel-join loop regression. Outcomes were 61 completed traces, two matching stable conditional waits, and four matching bounded loop prefixes. It compares externally visible waiting activities, worker inputs, controlled messages, and timer advances.

Complete element accounting and behavioral traces are separate evidence. The trace suite does not enumerate every possible data value or prove arbitrary Camunda extensions equivalent. Java business implementations remain application code. See [the migration scope](../bpmn.md) for supported semantics and explicit rejections.

## Reproduce

Start with `nix develop`, `task setup`, `task generate`, and `task build`. Use a disposable Postgres database for verification:

```sh
export ORQFLOW_TEST_DATABASE_URL='postgres://user:password@127.0.0.1:5432/orqflow_test?sslmode=disable'
task check
bash tools/verification/coverage.sh
bash tools/verification/camunda.sh
ORQFLOW_DATABASE_URL="$ORQFLOW_TEST_DATABASE_URL" bash tools/verification/browser.sh
```

The browser wrapper starts and stops its own backend and generated worker on port `17410`. The reference wrapper starts and stops Camunda on port `18080`. Both ports must be free. PostgreSQL integration tests create independent schemas; browser tests deploy synthetic workflows in the selected database.

Browser captures are written under `.orqflow/evidence/`; Playwright traces, videos, and failure details are under `.orqflow/playwright/`. Go coverage is saved in `.orqflow/coverage.out` and `.orqflow/coverage-functions.txt`; web coverage is in `apps/web/coverage/`. The [CI workflow](../../.github/workflows/check.yml) publishes these results and service logs as a `verification-evidence` artifact. See [testing](../testing.md) for prerequisites and details of the 95% coverage gates.
