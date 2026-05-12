#!/usr/bin/env bash
set -euo pipefail

repo="$(pwd)"
ports=(17400 17402 5173 18080 18081)
pids=()
seen=" "

is_repo_pid() {
	pid="$1"
	if [ ! -d /proc ]; then
		return 0
	fi
	cwd="$(readlink "/proc/${pid}/cwd" 2>/dev/null || true)"
	case "${cwd}" in
		"${repo}"|"${repo}"/*) return 0 ;;
	esac
	return 1
}

add_pid() {
	pid="$1"
	case "${pid}" in
		""|*[!0-9]*) return 0 ;;
	esac
	if [ "${pid}" = "$$" ] || [ "${pid}" = "$PPID" ]; then
		return 0
	fi
	case "${seen}" in
		*" ${pid} "*) return 0 ;;
	esac
	if kill -0 "${pid}" 2>/dev/null; then
		seen="${seen}${pid} "
		pids+=("${pid}")
	fi
}

for port in "${ports[@]}"; do
	if command -v lsof >/dev/null 2>&1; then
		while IFS= read -r pid; do add_pid "${pid}"; done < <(lsof -nP -tiTCP:"${port}" -sTCP:LISTEN 2>/dev/null || true)
	elif command -v fuser >/dev/null 2>&1; then
		for pid in $(fuser -n tcp "${port}" 2>/dev/null || true); do add_pid "${pid}"; done
	fi
done

if command -v pgrep >/dev/null 2>&1 && [ -d /proc ]; then
	while IFS= read -r pid; do
		is_repo_pid "${pid}" || continue
		cmd="$(tr "\0" " " <"/proc/${pid}/cmdline" 2>/dev/null || true)"
		case "${cmd}" in
			*"orqflow serve"*|*"orqflow modeler"*|*"go run ./examples/orders-mini"*|*"@orqflow/web dev"*|*"vite"*) add_pid "${pid}" ;;
		esac
	done < <(pgrep -f "orqflow|orders-mini|@orqflow/web|vite" 2>/dev/null || true)
fi

if [ "${#pids[@]}" -eq 0 ]; then
	echo "No local OrqFlow processes found."
	exit 0
fi

echo "Stopping local OrqFlow processes: ${pids[*]}"
kill "${pids[@]}" 2>/dev/null || true
sleep 1

alive=()
for pid in "${pids[@]}"; do
	if kill -0 "${pid}" 2>/dev/null; then
		alive+=("${pid}")
	fi
done
if [ "${#alive[@]}" -gt 0 ]; then
	echo "Force stopping local OrqFlow processes: ${alive[*]}"
	kill -KILL "${alive[@]}" 2>/dev/null || true
fi
