#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
: "${ORQFLOW_TEST_DATABASE_URL:?Set ORQFLOW_TEST_DATABASE_URL to a disposable test database}"
psql "$ORQFLOW_TEST_DATABASE_URL" -v ON_ERROR_STOP=1 -c 'SELECT 1' > /dev/null
mkdir -p .orqflow
go test -race -tags=e2e -coverpkg=./... ./... -coverprofile=.orqflow/coverage.out
go tool cover -func=.orqflow/coverage.out > .orqflow/coverage-functions.txt

# Count every instrumented Go statement, including generated code and examples.
# The same block may be exercised by more than one package's tests.
awk '
  NR > 1 { statements[$1] = $2; covered[$1] = covered[$1] || $3 > 0 }
  END {
    for (block in statements) {
      total += statements[block]
      if (covered[block]) hit += statements[block]
    }
    percent = total ? 100 * hit / total : 0
    printf "Go statement coverage: %.4f%% (%d/%d); required: 95%%\n", percent, hit, total
    if (percent < 95) exit 1
  }
' .orqflow/coverage.out
