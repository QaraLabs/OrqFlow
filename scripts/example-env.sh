#!/usr/bin/env bash
set -euo pipefail

approve="${APPROVE:-}"

case "${approve}" in
	y|Y|yes|YES)
		cp .env.example .env
		echo "Refreshed .env from .env.example."
		exit 0
		;;
esac

if [ -t 0 ]; then
	while true; do
		read -r -p "Refresh .env from .env.example? [y/n] " answer
		case "${answer}" in
			y|Y|yes|YES)
				cp .env.example .env
				echo "Refreshed .env from .env.example."
				exit 0
				;;
			n|N|no|NO)
				echo "Leaving .env unchanged."
				exit 0
				;;
			*)
				echo "Please answer y or n."
				;;
		esac
	done
fi

echo "Leaving .env unchanged because stdin is not interactive. Run task example APPROVE=y to refresh it from .env.example."
