# Commands

The root `Taskfile.yml` is the command source of truth. Run `task` or `task --list` to see the curated public command surface.

## Public Task Commands

- `task setup`: install JS workspace dependencies with `pnpm install`, symlink repo-local VS Code/Zed extensions when the editor install folders already exist, and rebuild the local Zed grammar artifact.
- `task generate`: run `sqlc generate`, validate/generate the example contract, and run `go generate ./...`.
- `task build`: run generation, build `bin/orqflow`, `bin/orqc`, `bin/orqlsp`, and build web assets.
- `task check`: run `task test` and `task lint`.
- `task release-check`: run pre-release validation for the unified runtime, web, and modeler image surface.
- `task test`: run generation, `go test ./...`, and `pnpm --filter @orqflow/web test`.
- `task lint`: run generation, `sqlc vet`, contract check, `go vet ./...`, cached `golangci-lint run ./...`, cached web lint, and cached web type-check.
- `task release-check:backend`: build the runtime, run DB/e2e checks, backend tests, and unified Docker image build.
- `task release-check:web`: build web assets, run web lint, type-check, and web tests.
- `task release-check:modeler`: build web + backend dependencies, run modeler startup checks, and web/modeler tests.
- `task fmt`: format Go files with gofumpt/gci and web files with Prettier.
- `task dev`: run the OrqFlow runtime and Vite web dev server.
- `task example APPROVE=y`: prepare local runtime files, preflight-validate the example `.orq` file and runtime env, start runtime/receiver/web processes, and deploy the current local example workflow.
- `task demo`: drive the running bundled example through HTTP API and operator flows.
- `task init`: create or merge local `.env`.
- `task clean APPROVE=y`: stop local processes, stop Compose services, remove the Postgres Docker volume, and remove local runtime/build artifacts.

Internal tasks start with `_` and are hidden from `task --list`.

## Runtime CLI

`task build` writes binaries to `bin/`. Inside the direnv-enabled project shell, `orqflow` resolves to the repo-local `./bin/orqflow` wrapper and runs `task build` first when that binary is missing.

```bash
./bin/orqflow serve
./bin/orqflow serve --role api
./bin/orqflow serve --role worker
```

Starts the runtime. The default role is `all`, which runs the HTTP API and worker loop in one process. `--role api` runs only the HTTP API; `--role worker` runs only execution workers. Split roles when scaling API and workers independently. With the default localhost Postgres URL, `serve` can start the local Compose `postgres` service if Postgres is unavailable.

```bash
orqflow deploy examples/orders-mini/workflow.orq
```

Deploys a committed `.orq` file. Without an explicit path, the CLI discovers the only tracked `.orq` file in the git repository. Git deployments require a tracked, clean workflow file and send remote URL, commit hash, branch, actor, and CI metadata.

```bash
orqflow deploy --local examples/orders-mini/workflow.orq
```

Deploys current local file content without requiring a clean git commit. The deploy client uses `--url`, then `ORQFLOW_URL`, then `ORQFLOW_API`, then `http://127.0.0.1:17400`. It uses `--token`, then `ORQFLOW_TOKEN`, then `ORQFLOW_CONTROL_TOKEN`, then `ORQFLOW_DEPLOY_TOKEN`.

```bash
orqflow modeler examples/orders-mini/workflow.orq
```

Runs the local layout modeler on `:17402` by default. Omit the path only when the current git repository has exactly one tracked `.orq` file. Use `--addr` to change the listen address and `--no-open` to avoid launching a browser. The legacy `--workflow examples/orders-mini/workflow.orq` form still works.

```bash
orqflow validate examples/orders-mini/workflow.orq
orqflow validate examples/orders-mini/workflow.orq --payload-json '{"customer_id":"..."}'
orqflow validate examples/orders-mini/workflow.orq --runtime-env
```

Validates a workflow file and optionally validates a JSON payload against the active `start` receiver schema. `--runtime-env` also checks that runtime environment variables provide URLs for declared logical backends. The legacy `--workflow examples/orders-mini/workflow.orq` form still works.

## Contract CLI

```bash
./bin/orqc check examples/orders-mini/workflow.orq
./bin/orqc generate examples/orders-mini/workflow.orq examples/orders-mini/gen
./bin/orqc compatibility previous.orq examples/orders-mini/workflow.orq
```

`orqc generate` writes the native Go package plus `rpc/contract.proto`, protobuf Go files, grpc-gateway files, `contract.gateway.yaml`, and `contract.swagger.json`. Legacy flag forms still work: `check --in`, `generate --in --out`, and `compatibility --old --new`. See [Contract DSL](./contract-dsl.md) and [Go And Generation](../docs/agents/go-and-generation.md).

## Language Server

```bash
./bin/orqlsp
```

`orqlsp` speaks LSP over stdin/stdout. The editor extensions use the workspace `bin/orqlsp` when present:

- VS Code: `editors/vscode/orqflow-syntax`.
- Zed: `editors/zed/orqflow`.

See [Editor Support](./editors.md) for install and extension rebuild commands.

## Example Process Graph

`task example APPROVE=y` validates `examples/orders-mini/workflow.orq` and runtime backend env first, then ultimately runs `pnpm run example`, which starts:

- `./bin/orqflow serve` in the default `all` role
- `go run ./examples/orders-mini`
- `bash scripts/example-deploy.sh`, then `pnpm --filter @orqflow/web dev`

The deploy script retries `./bin/orqflow deploy --local examples/orders-mini/workflow.orq` until the runtime is reachable.
