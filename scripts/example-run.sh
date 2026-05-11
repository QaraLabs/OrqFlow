#!/usr/bin/env bash
set -euo pipefail

set -a
. ./.env.example
if [ -f .env ]; then
	. ./.env
fi
set +a

pnpm run example
