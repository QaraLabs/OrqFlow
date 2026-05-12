# tree-sitter-orq

Tree-sitter grammar used by the repo-local Zed extension for OrqFlow `.orq`
contracts.

The grammar intentionally mirrors the supported DSL surface at a practical
editor level. The Go parser remains the source of truth for semantic validation;
this grammar gives Zed a syntax tree for highlighting, brackets, outline, and
future editor queries.

Regenerate and verify:

```bash
npx --yes tree-sitter-cli@0.26.8 generate
npx --yes tree-sitter-cli@0.26.8 parse -q ../../examples/orders-mini/workflow.orq
npx --yes tree-sitter-cli@0.26.8 query ../zed/orqflow/languages/orqflow/highlights.scm ../../examples/orders-mini/workflow.orq
```

Build the grammar WASM consumed by the repo-local Zed extension:

```bash
npx --yes tree-sitter-cli@0.26.8 build --wasm . --output ../zed/orqflow/grammars/orq.wasm
```
