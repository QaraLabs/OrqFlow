#!/usr/bin/env bash
set -euo pipefail

url="${1:?usage: open-url-when-ready.sh URL}"
attempts="${2:-60}"

open_url() {
	case "$(uname -s)" in
		Darwin) open "$url" >/dev/null 2>&1 ;;
		MINGW*|MSYS*|CYGWIN*) cmd.exe /c start "" "$url" >/dev/null 2>&1 ;;
		*) xdg-open "$url" >/dev/null 2>&1 ;;
	esac
}

for _ in $(seq 1 "$attempts"); do
	if curl -fsS "$url" >/dev/null 2>&1; then
		open_url || true
		exit 0
	fi
	sleep 1
done

printf 'Timed out waiting for %s\n' "$url" >&2
