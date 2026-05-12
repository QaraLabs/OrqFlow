# Editor Support

OrqFlow ships local editor integrations for `.orq` contracts:

- `editors/vscode/orqflow-syntax`: VS Code extension with TextMate syntax highlighting and an `orqlsp` bridge.
- `editors/zed/orqflow`: Zed language extension with Tree-sitter syntax highlighting and an `orqlsp` bridge.
- `editors/tree-sitter-orq`: Tree-sitter grammar used by the Zed extension.

The Go parser and validator remain the source of truth for DSL semantics. Editor grammars provide highlighting and structure; `orqlsp` provides diagnostics, document symbols, and go-to-definition.

## Build The Language Server

From the repository root:

```bash
task build
```

This writes `bin/orqlsp`. The Zed extension starts the opened worktree's `bin/orqlsp`. The VS Code extension also prefers workspace `bin/orqlsp`; if it is missing, VS Code falls back to `orqlsp` on `PATH` and supports the `orqflow.lsp.path` setting.

## Zed

Install the repo-local extension on Linux with a symlink:

```bash
mkdir -p ~/.local/share/zed/extensions/installed
ln -sfn "$PWD/editors/zed/orqflow" ~/.local/share/zed/extensions/installed/orqflow
```

Restart Zed or reload the window after installing. Because this is a symlink, edits under `editors/zed/orqflow` are picked up by the local installation after reload.

The repository includes a Nix dev shell with Zed extension tooling. With direnv:

```bash
direnv allow
```

Without direnv:

```bash
nix develop
```

Check the extension:

```bash
cd editors/zed/orqflow
rustup target add wasm32-wasip1 wasm32-wasip2
rustup run stable cargo check --target wasm32-wasip1
```

Build the local extension WASM component:

```bash
cd editors/zed/orqflow
rustup run stable cargo component build --release
cp target/wasm32-wasip1/release/orqflow_zed.wasm extension.wasm
```

Regenerate and test the Tree-sitter grammar:

```bash
cd editors/tree-sitter-orq
npx --yes tree-sitter-cli@0.26.8 generate
npx --yes tree-sitter-cli@0.26.8 parse -q ../../examples/orders-mini/workflow.orq
npx --yes tree-sitter-cli@0.26.8 query ../zed/orqflow/languages/orqflow/highlights.scm ../../examples/orders-mini/workflow.orq
```

Build the grammar WASM used by the local symlink installation:

```bash
npx --yes tree-sitter-cli@0.26.8 build --wasm editors/tree-sitter-orq --output editors/zed/orqflow/grammars/orq.wasm
```

`extension.wasm`, `grammars/*.wasm`, and `target/` are local build outputs and are ignored.

Troubleshooting:

- Check `~/.local/share/zed/logs/Zed.log` for extension or LSP startup failures.
- Run `task build` if Zed reports that `orqlsp` is missing.
- Reload Zed after changing `extension.toml`, Rust extension code, or grammar WASM.

## VS Code

Start a development host from the repository root:

```bash
code --extensionDevelopmentPath="$PWD/editors/vscode/orqflow-syntax" "$PWD"
```

The VS Code extension uses:

- `syntaxes/orq.tmLanguage.json` for syntax highlighting.
- `language-configuration.json` for comments and brackets.
- `extension.js` to start `orqlsp`, forward document changes, publish diagnostics, and implement go-to-definition.

If the opened workspace does not contain `bin/orqlsp`, configure an absolute language-server path:

```json
{
  "orqflow.lsp.path": "/absolute/path/to/orqlsp"
}
```

The extension has no runtime npm dependencies. The `@types/vscode` dev dependency is only for local editor API typing.
