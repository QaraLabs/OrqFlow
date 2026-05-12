#!/usr/bin/env bash
set -euo pipefail

set -a
. ./.env.example
if [ -f .env ]; then
	. ./.env
fi
set +a

workflow="${ORQFLOW_EXAMPLE_WORKFLOW:-examples/orders-mini/workflow.orq}"

echo "Validating ${workflow} and runtime environment..."
./bin/orqflow validate --workflow "${workflow}" --runtime-env
