# Final Orq v1 DSL

This guide is for agents and LLM-assisted edits that touch `.orq` contracts, workflow documentation, generated contract docs, or runtime behavior descriptions. Repository-wide behavior lives in `AGENTS.md`; Go and generation details live in [go-and-generation.md](./go-and-generation.md).

## Primary Syntax

Use the final v1 flow vocabulary in all new docs and examples:

- `start ReceiverName -> target`: declare the single workflow entry receiver.
- `call name CubeName -> target`: execute a service cube through its logical backend.
- `task name TaskName -> target`: create a typed manual, system, or automatic OrqFlow task.
- `wait name ReceiverName timeout 24h -> target`: wait for a later receiver message.
- `wait name 5m -> target`: pause on a timer.
- `choose name { ... }`: ordered first-match routing with one `default`.
- `choose name mode many { ... }`: conditional fan-out; every matching route starts a token, and `default` runs only when none match.
- `fork name { ... }`: unconditional fan-out into one token per route.
- `join name wait all|any|quorum N { ... }`: converge branch arrivals before continuing.
- `race name { ... }`: continue with the first completed case.
- `repeat name timeout duration -> target { ... }`: bounded loop with delayed `again` routes and `exit` routes.
- `end ok|failure|cancel name`: terminal request outcome.

Do not present legacy draft syntax as the normal authoring model. Legacy compatibility mentions are acceptable only when the paragraph explicitly says they are compatibility behavior for old contracts or API/event names.

## Runtime Semantics

- The runtime is deployment-driven. It starts without an active workflow and activates only a deployed snapshot from `orqflow deploy` or `POST /api/v1/deployments`.
- New requests pin to the active `workflowSnapshotId` at creation time. Later deployments affect only new requests unless an operator teleports a request.
- Worker execution is token-based and coordinated through Postgres leases. Multiple workers can claim ready execution rows with `FOR UPDATE SKIP LOCKED`.
- `call` blocks dispatch to `POST {backendBaseURL}/services/{topic}`. Backend names come from the contract `backends` block and runtime `ORQFLOW_BACKENDS` or `ORQFLOW_BACKEND_URL`.
- Service calls use `Idempotency-Key: <requestId>:<executionId>:<blockId>`. Backends should treat that key as the durable deduplication key for side effects.
- `wait` on a receiver parks an execution until the matching message endpoint receives a payload or timeout behavior routes it.
- Timer `wait` blocks set a future `run_at` and become ready after the delay.
- `choose` is deterministic first-match routing. `choose mode many` starts all matching branches.
- `fork` always starts all outgoing branches. `join` and `race` are the final v1 coordination blocks for convergence and first-completion behavior.
- `repeat` is the supported cycle form. Re-entry routes must use `again ... after duration`, and exits must include a default path.
- `end ok`, `end failure`, and `end cancel` set the request outcome and terminate remaining live tokens for the request outcome.
- Manual `task` blocks create durable pending task state. They can be completed from the OrqFlow Web UI or through `POST /tasks/{taskTopic}/complete` with `requestId`, `taskId`, and typed `output`.
- Side-effect `call` blocks can declare `undo CubeName`. `end failure ... rollback` and `end cancel ... rollback` execute successful undo cubes in reverse order and create an incident if an undo fails.

## Validation And Generation

Use the root Taskfile as the source of truth:

```bash
task generate
task test
task lint
task check
```

Focused contract commands:

```bash
./bin/orqc check examples/orders-mini/workflow.orq
./bin/orqc generate examples/orders-mini/workflow.orq examples/orders-mini/gen
./bin/orqc compatibility previous.orq examples/orders-mini/workflow.orq
orqflow validate examples/orders-mini/workflow.orq --runtime-env
```

When changing parsing, validation, generation, SQL queries, migrations, or `examples/orders-mini/workflow.orq`, run `task generate` and include regenerated committed artifacts. Pair DSL behavior changes with focused parser/contract/generator tests before the broader `task test` or `task check`.

## Documentation Rules

- Prefer block terms over implementation-era wording: "block", "route", "branch", "token", "receiver message", and "timer wait".
- Describe the final v1 syntax directly before discussing internals or compatibility.
- Keep examples consistent with `syntax = "orq/v1"`.
- Keep generated files and local runtime state rules from `AGENTS.md`: generated outputs are committed; `.env` and `.orqflow/` are local ignored state.
- If a doc must name an old API enum, event type, or persisted value, label the paragraph as legacy compatibility and explain the final v1 DSL block it represents.
