# Verification results

Local verification on 2026-10-02 uses the final implementation, PostgreSQL integration tests, generated worker consumers and the race detector. The Go gate includes every package, generated file, command entrypoint and example; no coverage exclusions are applied.

Go statement coverage: **95.2105% (10337/10857)**. The gate requires 95% across the repository. This aggregate does not mean each individual package reaches 95%.

| Go package | Covered statements | Coverage |
| --- | ---: | ---: |
| `apps/backend` | 0/1 | 0.00% |
| `apps/backend/internal/app` | 46/46 | 100.00% |
| `apps/backend/internal/cmd` | 352/370 | 95.14% |
| `apps/backend/internal/config` | 122/123 | 99.19% |
| `apps/backend/internal/database` | 496/506 | 98.02% |
| `apps/backend/internal/database/dbgen` | 315/362 | 87.02% |
| `apps/backend/internal/httpapi` | 627/645 | 97.21% |
| `apps/backend/internal/operator` | 60/60 | 100.00% |
| `apps/backend/internal/runtime` | 2358/2479 | 95.12% |
| `apps/backend/internal/system` | 1/1 | 100.00% |
| `apps/backend/internal/workflow` | 915/959 | 95.41% |
| `cmd/orqc` | 214/223 | 95.96% |
| `cmd/orqflow` | 0/3 | 0.00% |
| `cmd/orqlsp` | 0/3 | 0.00% |
| `examples/migration` | 12/23 | 52.17% |
| `examples/migration/gen/order` | 22/33 | 66.67% |
| `examples/typed-migration` | 8/22 | 36.36% |
| `examples/typed-migration/gen/typedmigration` | 34/34 | 100.00% |
| `examples/worker` | 21/26 | 80.77% |
| `examples/worker/gen/worker` | 1/12 | 8.33% |
| `packages/go/orqbpmn` | 450/455 | 98.90% |
| `packages/go/orqclient` | 306/319 | 95.92% |
| `packages/go/orqcontract` | 2014/2114 | 95.27% |
| `packages/go/orqexpr` | 379/394 | 96.19% |
| `packages/go/orqgen` | 353/370 | 95.41% |
| `packages/go/orqgraph` | 616/630 | 97.78% |
| `packages/go/orqlsp` | 509/536 | 94.96% |
| `packages/go/orqtest` | 106/108 | 98.15% |

Measure it with `nix develop -c bash tools/verification/coverage.sh` after setting `ORQFLOW_TEST_DATABASE_URL` to a disposable PostgreSQL database. The raw profile is `.orqflow/coverage.out`; the function report is `.orqflow/coverage-functions.txt`.

Web measurements and browser results are summarized in the [evidence index](README.md). Branch coverage is reported separately from the 95% statement/line gates. The scripts and [CI workflow](../../.github/workflows/check.yml) reproduce the checks and upload their raw artifacts.
