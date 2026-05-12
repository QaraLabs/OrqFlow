# OrqFlow for Zed

This language directory is loaded by the repo-local Zed extension in
`editors/zed/orqflow`.

It provides Tree-sitter based highlighting and starts `orqlsp` for diagnostics,
document symbols, and go-to-definition. Build `bin/orqlsp` from the repository
root before opening `.orq` files in Zed:

```bash
task build
```

See [../../README.md](../../README.md) for install and rebuild commands.
