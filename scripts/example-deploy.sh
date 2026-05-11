#!/usr/bin/env bash
set -u

api_url="${ORQFLOW_URL:-${ORQFLOW_API:-http://127.0.0.1:17400}}"
workflow="${ORQFLOW_EXAMPLE_WORKFLOW:-examples/orders-mini/workflow.orq}"
attempts="${ORQFLOW_EXAMPLE_DEPLOY_ATTEMPTS:-150}"
sleep_seconds="${ORQFLOW_EXAMPLE_DEPLOY_SLEEP_SECONDS:-0.2}"
log_path="${ORQFLOW_EXAMPLE_DEPLOY_LOG:-.orqflow/example-deploy.log}"

mkdir -p "$(dirname "${log_path}")"

echo "Waiting for OrqFlow runtime at ${api_url}..."
for ((attempt = 1; attempt <= attempts; attempt++)); do
	if ./bin/orqflow deploy --local "${workflow}" --url "${api_url}" >"${log_path}" 2>&1; then
		cat "${log_path}"
		rm -f "${log_path}"
		exit 0
	fi
	if ! grep -qiE "connection refused|connect: connection refused|connection reset|no such host|i/o timeout" "${log_path}"; then
		cat "${log_path}" >&2
		exit 1
	fi
	sleep "${sleep_seconds}"
done

echo "Timed out waiting for OrqFlow runtime at ${api_url}; last deploy error:" >&2
cat "${log_path}" >&2
exit 1
