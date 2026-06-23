# Getting Started

## Requirements

- Go 1.26.1 or newer.
- Node.js >=25 with Corepack or a local pnpm install.
- pnpm >=11.
- go-task 3.x, exposed as `task`.
- sqlc for generated Postgres query code.
- Docker with Compose support for local Postgres.
- golangci-lint for `task lint` and `task check`.
- gofumpt and gci for `task fmt`.
- protoc plus the Go, gRPC, grpc-gateway, and OpenAPI protobuf plugins for generated transport artifacts.

The root `package.json` is the JS toolchain source of truth for Node/pnpm compatibility (`engines` and `packageManager`, `pnpm@11.0.0`).

Optional editor-extension development:

- Nix with direnv for the repo dev shell.
- cargo-component for the Zed Rust/WASM extension.
- tree-sitter CLI for regenerating and testing the `.orq` grammar used by Zed.

## Fresh Checkout

```bash
task setup
task generate
task build
task check
```

`task setup` installs the JS workspace dependencies for `apps/web`, symlinks the repo-local VS Code/Zed extensions when the editor extension install folders already exist, and rebuilds the local Zed grammar artifact. Backend, compiler, runtime, migrations, and examples are Go module code.

`task generate` refreshes SQLC output, Go generate outputs, and the committed example contract artifacts under `examples/orders-mini/gen`.

`task build` runs generation, builds `bin/orqflow`, `bin/orqc`, `bin/orqlsp`, and builds the web app.

`task check` runs `task test` followed by `task lint`.

`task release-check` runs the pre-release backend/web/modeler gate before release packaging.

## Run The Bundled Example

```bash
task example APPROVE=y
```

The example command:

- runs generation and builds `bin/orqflow`;
- stops stale local OrqFlow/example/web processes;
- copies `.env.example` to `.env`;
- creates `.orqflow`;
- starts `orqflow serve`, the example receiver backend, and Vite through `npm-run-all2`;
- waits for the runtime API and deploys current local `examples/orders-mini/workflow.orq` content with `orqflow deploy --local`.

The example owns local `.env` and `.orqflow` runtime state.

Drive the running example from another terminal:

```bash
task demo
```

Reset local runtime/build/DB artifacts:

```bash
task clean APPROVE=y
```

`task clean APPROVE=y` stops local processes, runs `docker compose down --remove-orphans --volumes`, removes the local Postgres Docker volume, and deletes generated local runtime/build files such as `.env`, `.orqflow`, `bin`, and web `dist`.

## Manual Runtime

```bash
task init
task dev
orqflow deploy examples/orders-mini/workflow.orq
```

`task init` creates or merges `.env`. `task dev` starts the runtime and web dev server. Inside the direnv-enabled project shell, `orqflow` resolves to the repo-local `./bin/orqflow` wrapper and runs `task build` first when that binary is missing.

For local unpublished workflow content:

```bash
orqflow deploy --local examples/orders-mini/workflow.orq
```

## Local Modeler

```bash
orqflow modeler examples/orders-mini/workflow.orq
```

The modeler is separate from `task dev`. It edits only `.orq` layout coordinates through local `/api/v1/modeler/*` endpoints. See [Modeler](./modeler.md).

## Editor Extensions

After `task build`, local editor extensions can use `bin/orqlsp` for diagnostics, document symbols, and go-to-definition.

Zed on Linux:

```bash
mkdir -p ~/.local/share/zed/extensions/installed
ln -sfn "$PWD/editors/zed/orqflow" ~/.local/share/zed/extensions/installed/orqflow
```

VS Code:

```bash
code --extensionDevelopmentPath="$PWD/editors/vscode/orqflow-syntax" "$PWD"
```

See [Editor Support](./editors.md).

## Next Pages

- [Commands](./commands.md)
- [Configuration](./configuration.md)
- [Runtime and Storage](./runtime-storage.md)
- [Examples](./examples.md)
- [Editor Support](./editors.md)
