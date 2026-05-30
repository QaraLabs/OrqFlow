#!/usr/bin/env bash
set -euo pipefail

set -a
. ./.env.example
if [ -f .env ]; then
	. ./.env
fi
set +a

api_url="${ORQFLOW_URL:-${ORQFLOW_API:-http://127.0.0.1:17400}}"
runtime_url="${api_url%/}/api/v1/operator/runtime"
expected_source_ref="${ORQFLOW_EXAMPLE_SOURCE_REF:-local:examples/orders-mini/workflow.orq}"
log_path="${ORQFLOW_EXAMPLE_SMOKE_LOG:-.orqflow/example-smoke.log}"
attempts="${ORQFLOW_EXAMPLE_SMOKE_ATTEMPTS:-120}"
sleep_seconds="${ORQFLOW_EXAMPLE_SMOKE_SLEEP_SECONDS:-0.5}"
example_pid=""
runtime_payload=""
deployed_hash=""

export ORQFLOW_DEMO_TIMEOUT_SECONDS="${ORQFLOW_DEMO_TIMEOUT_SECONDS:-90}"

cleanup() {
	status=$?
	if [ -n "${runtime_payload}" ]; then
		rm -f "${runtime_payload}"
	fi
	if [ -n "${example_pid}" ]; then
		kill "${example_pid}" 2>/dev/null || true
		bash scripts/stop-processes.sh >/dev/null 2>&1 || true
		wait "${example_pid}" 2>/dev/null || true
	fi
	exit "${status}"
}
trap cleanup EXIT INT TERM

runtime_matches() {
	payload="$1"
	deployed_hash="$(sed -n "s/^Deployed ${expected_source_ref//\//\\/} as //p" "${log_path}" | tail -n 1)"
	if [ -z "${deployed_hash}" ]; then
		return 1
	fi
	if command -v jq >/dev/null 2>&1; then
		jq -e --arg expected_source_ref "${expected_source_ref}" --arg deployed_hash "${deployed_hash}" '
			.workflowStatus.sourceRef == $expected_source_ref
			and .workflowStatus.shortCommitHash == $deployed_hash
			and (.workflowDefinition | type == "object")
			and ((.workflowDefinition.name // "") != "")
			and ((.workflowDefinition.blocks // []) | length > 0)
		' "${payload}" >/dev/null
		return
	fi

	grep -Fq "\"sourceRef\":\"${expected_source_ref}\"" "${payload}" &&
		grep -Fq "\"shortCommitHash\":\"${deployed_hash}\"" "${payload}" &&
		grep -q "\"workflowDefinition\"" "${payload}" &&
		grep -q "\"blocks\"" "${payload}"
}

mkdir -p "$(dirname "${log_path}")"
: >"${log_path}"

echo "Starting OrqFlow example for smoke test..."
pnpm run example >"${log_path}" 2>&1 &
example_pid=$!

echo "Waiting for deployed runtime at ${runtime_url}..."
runtime_payload="$(mktemp)"
for ((attempt = 1; attempt <= attempts; attempt++)); do
	if ! kill -0 "${example_pid}" 2>/dev/null; then
		echo "Example process exited before runtime became ready. Last logs:" >&2
		tail -n 80 "${log_path}" >&2 || true
		exit 1
	fi

	if curl -fsS "${runtime_url}" >"${runtime_payload}" 2>/dev/null &&
		runtime_matches "${runtime_payload}"; then
		rm -f "${runtime_payload}"
		runtime_payload=""
		echo "Runtime is serving ${expected_source_ref}."
		task demo
		echo "Example smoke passed."
		exit 0
	fi

	sleep "${sleep_seconds}"
done

echo "Timed out waiting for runtime deployment ${expected_source_ref}. Last runtime payload:" >&2
cat "${runtime_payload}" >&2 || true
echo >&2
echo "Last example logs:" >&2
tail -n 120 "${log_path}" >&2 || true
exit 1
