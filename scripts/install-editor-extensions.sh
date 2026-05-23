#!/usr/bin/env bash
set -euo pipefail

ROOT_DIR="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"

install_symlink() {
  local name="$1"
  local source="$2"
  local install_dir="$3"
  local target="$4"

  if [[ ! -d "$source" ]]; then
    printf 'Skipping %s extension: source directory is missing: %s\n' "$name" "$source"
    return
  fi

  if [[ ! -d "$install_dir" ]]; then
    printf 'Skipping %s extension: install directory is missing: %s\n' "$name" "$install_dir"
    return
  fi

  if [[ -e "$target" && ! -L "$target" ]]; then
    printf 'Skipping %s extension: target exists and is not a symlink: %s\n' "$name" "$target"
    return
  fi

  ln -sfn "$source" "$target"
  printf 'Installed %s extension: %s -> %s\n' "$name" "$target" "$source"
}

build_zed_grammar() {
  local grammar_dir="$ROOT_DIR/editors/tree-sitter-orq"
  local output="$ROOT_DIR/editors/zed/orqflow/grammars/orq.wasm"

  if [[ ! -d "$grammar_dir" ]]; then
    printf 'Skipping Zed grammar build: source directory is missing: %s\n' "$grammar_dir"
    return
  fi

  if ! command -v npx >/dev/null 2>&1; then
    printf 'Skipping Zed grammar build: npx is not available\n'
    return
  fi

  mkdir -p "$(dirname "$output")"
  npx --yes tree-sitter-cli@0.26.8 build --wasm "$grammar_dir" --output "$output"
  printf 'Built Zed grammar: %s\n' "$output"
}

install_symlink \
  "VS Code" \
  "$ROOT_DIR/editors/vscode/orqflow-syntax" \
  "$HOME/.vscode/extensions" \
  "$HOME/.vscode/extensions/qaralabs.orqflow-syntax"

if [[ -d "$HOME/.local/share/zed/extensions/installed" ]]; then
  build_zed_grammar
fi

install_symlink \
  "Zed" \
  "$ROOT_DIR/editors/zed/orqflow" \
  "$HOME/.local/share/zed/extensions/installed" \
  "$HOME/.local/share/zed/extensions/installed/orqflow"
