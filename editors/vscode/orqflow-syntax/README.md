# OrqFlow Syntax for VS Code

This extension provides `.orq` syntax highlighting and starts `orqlsp` for parser, validator, typo diagnostics, deprecated warnings, and go-to-definition across local DSL references: top-level declarations, receiver/cube references, cube `on_error` declarations, flow block targets, and layout flow references.

Build the language server from the repository root before using the extension locally:

```bash
task build
```

If `bin/orqlsp` is not in the current workspace, set `orqflow.lsp.path` to an absolute executable path.

For local development, start VS Code with:

```bash
code --extensionDevelopmentPath="$PWD/editors/vscode/orqflow-syntax" "$PWD"
```

The extension has no runtime npm dependencies.

The Zed extension uses a separate Tree-sitter grammar under
`editors/tree-sitter-orq`. Keep the TextMate grammar here aligned with DSL
keyword changes until the editor grammars are generated from shared metadata.
