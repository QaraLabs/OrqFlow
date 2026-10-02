#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."
: "${ORQFLOW_TEST_DATABASE_URL:?Set ORQFLOW_TEST_DATABASE_URL to a disposable PostgreSQL database}"
psql "$ORQFLOW_TEST_DATABASE_URL" -v ON_ERROR_STOP=1 -c 'SELECT 1' > /dev/null
export ORQFLOW_CAMUNDA_URL=http://127.0.0.1:18080/engine-rest
if curl --fail --silent --max-time 1 "$ORQFLOW_CAMUNDA_URL/engine" > /dev/null 2>&1; then
  echo "Port 18080 already serves Camunda; run the tests directly to use that instance." >&2
  exit 1
fi
reference_dir="$PWD/bin/camunda-reference"
archive="$reference_dir/run.tar.gz"
mkdir -p "$reference_dir" .orqflow
if [[ ! -f "$archive" ]]; then
  curl --fail --location --retry 3 \
    https://downloads.camunda.cloud/release/camunda-bpm/run/7.24/camunda-bpm-run-7.24.0.tar.gz \
    --output "$archive.part"
  mv "$archive.part" "$archive"
fi
echo "b4bc0583ad992718629df34e54e7deb256d39c3fe45b46362c35fd80004ed634  $archive" | sha256sum --check
tar -xzf "$archive" -C "$reference_dir"
java "-Dloader.path=$reference_dir/internal/rest/,$reference_dir/configuration/userlib/" \
  "-Dcamunda.deploymentDir=$reference_dir/configuration/resources" \
  -jar "$reference_dir/internal/camunda-bpm-run-core.jar" \
  "--spring.config.location=file:$PWD/tools/verification/camunda.yml" \
  > .orqflow/camunda-reference.log 2>&1 &
reference_pid=$!
trap 'kill "$reference_pid" 2>/dev/null || true' EXIT
curl --fail --silent --show-error --retry 60 --retry-all-errors --retry-delay 1 --retry-max-time 90 \
  "$ORQFLOW_CAMUNDA_URL/engine" > /dev/null
kill -0 "$reference_pid"
go test ./apps/backend/internal/app -run '^TestCamunda' -count=1 -timeout=15m -v
