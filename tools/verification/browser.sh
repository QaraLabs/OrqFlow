#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
: "${ORQFLOW_DATABASE_URL:?Set ORQFLOW_DATABASE_URL to a disposable test database}"
psql "$ORQFLOW_DATABASE_URL" -v ON_ERROR_STOP=1 -c 'SELECT 1' > /dev/null
export ORQFLOW_HTTP_ADDR=127.0.0.1:17410
export ORQFLOW_URL=http://127.0.0.1:17410
export ORQFLOW_WEB_URL="$ORQFLOW_URL"
export ORQFLOW_ROLE=all
export ORQFLOW_CONTROL_TOKEN=
export ORQFLOW_DEPLOY_TOKEN=
export ORQFLOW_WORKER_TOKEN=
if curl --fail --silent --max-time 1 "$ORQFLOW_URL/healthz" > /dev/null 2>&1; then
  echo "Port 17410 is already serving an API; use an isolated test environment." >&2
  exit 1
fi
export PLAYWRIGHT_BROWSERS_PATH="$PWD/bin/playwright"
mkdir -p .orqflow
backend_pid=
worker_pid=
cleanup() {
  if [[ -n "$worker_pid" ]]; then kill "$worker_pid" 2>/dev/null || true; fi
  if [[ -n "$backend_pid" ]]; then kill "$backend_pid" 2>/dev/null || true; fi
}
trap cleanup EXIT
bin/orqflow serve > .orqflow/browser-backend.log 2>&1 &
backend_pid=$!
curl --fail --silent --show-error --retry 30 --retry-connrefused --retry-delay 1 --retry-max-time 30 "$ORQFLOW_URL/readyz" > /dev/null
kill -0 "$backend_pid"
go build -o bin/migration-worker ./examples/migration
bin/migration-worker > .orqflow/browser-worker.log 2>&1 &
worker_pid=$!
if [[ -n "${CHROMIUM_EXECUTABLE_PATH:-}" ]]; then
  pnpm --filter @orqflow/web exec playwright install ffmpeg
else
  pnpm --filter @orqflow/web exec playwright install chromium ffmpeg
fi
pnpm --filter @orqflow/web exec playwright test
