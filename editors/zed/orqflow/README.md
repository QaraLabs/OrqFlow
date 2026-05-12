# OrqFlow for Zed

Repo-local Zed extension for `.orq` files.

Features:

- Tree-sitter syntax highlighting.
- Bracket/comment configuration for OrqFlow contracts.
- `orqlsp` diagnostics, document symbols, and go-to-definition.

Local install on Linux:

```bash
mkdir -p ~/.local/share/zed/extensions/installed
ln -sfn "$PWD/editors/zed/orqflow" ~/.local/share/zed/extensions/installed/orqflow
go build -o bin/orqlsp ./cmd/orqlsp
```

The extension starts `./bin/orqlsp` from the opened worktree. Run `task build`
from the repository root before opening `.orq` files in Zed.

The repository includes a Nix dev shell. With direnv:

```bash
direnv allow
```

Without direnv, enter it manually:

```bash
nix develop
```

Zed extension development requires a WebAssembly component build:

```bash
rustup target add wasm32-wasip1 wasm32-wasip2
rustup run stable cargo component build --release
cp target/wasm32-wasip1/release/orqflow_zed.wasm extension.wasm
```

Rebuild the grammar WASM from the repository root after changing
`editors/tree-sitter-orq/grammar.js`:

```bash
npx --yes tree-sitter-cli@0.26.8 build --wasm editors/tree-sitter-orq --output editors/zed/orqflow/grammars/orq.wasm
```

`extension.wasm`, `grammars/*.wasm`, and `target/` are local build outputs.
