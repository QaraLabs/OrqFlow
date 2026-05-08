# OrqFlow Syntax for VS Code

This extension provides `.orq` syntax highlighting and starts `orqlsp` for parser, validator, and typo diagnostics.

Build the language server from the repository root before using the extension locally:

```bash
task build
```

If `bin/orqlsp` is not in the current workspace, set `orqflow.lsp.path` to an absolute executable path.

For local development, start VS Code with:

```bash
code --extensionDevelopmentPath="$PWD"
```

The extension has no runtime npm dependencies.
