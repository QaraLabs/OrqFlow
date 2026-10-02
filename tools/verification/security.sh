#!/usr/bin/env bash
set -euo pipefail
cd "$(dirname "$0")/../.."

# Include development dependencies: the local modeler and test tooling run code.
pnpm audit
mkdir -p bin
GOBIN="$PWD/bin" go install golang.org/x/vuln/cmd/govulncheck@v1.8.0
bin/govulncheck ./...
# Scan the entire module graph, including dependencies without reachable calls.
bin/govulncheck -C ./cmd/orqflow -scan=module

cargo-audit audit --file editors/zed/orqflow/Cargo.lock --deny warnings

# The standalone grammar package is intentionally outside the pnpm workspace.
# Resolve its manifest in a temporary directory without running install scripts.
mkdir -p .orqflow
audit_dir=$(mktemp -d "$PWD/.orqflow/editor-audit.XXXXXX")
trap 'rm -rf "$audit_dir"' EXIT
cp editors/tree-sitter-orq/package.json "$audit_dir/package.json"
npm install --prefix "$audit_dir" --package-lock-only --ignore-scripts --no-audit \
  --cache "$PWD/.orqflow/npm-cache"
npm audit --prefix "$audit_dir" --cache "$PWD/.orqflow/npm-cache"
