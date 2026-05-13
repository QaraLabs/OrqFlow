# Examples

## Orders Mini

Path: `examples/orders-mini`

- `workflow.orq`: feature showcase workflow contract and modeler layout.
- `gen/ordersv1`: committed generated Go integration package.
- `gen/ordersv1/rpc`: committed protobuf, gRPC, grpc-gateway, gateway config, and Swagger artifacts.
- `backend.go`: tiny receiver/service backend using generated server helpers.
- `cmd/run-demo`: Go API driver for the live runtime/operator example.
- `README.md`: example-specific notes.

## Run The Example

```bash
task example APPROVE=y
```

The command creates local `.env` and `.orqflow`, stops stale local processes, validates `examples/orders-mini/workflow.orq` plus runtime backend env, starts the runtime without an active workflow, deploys current local workflow content through `orqflow deploy --local`, starts the receiver backend, and starts the web UI.

The example deploy script retries until the runtime API is reachable:

```bash
./bin/orqflow deploy --local examples/orders-mini/workflow.orq --url http://127.0.0.1:17400
```

Drive it from another terminal:

```bash
task demo
```

Clean up:

```bash
task clean APPROVE=y
```

See [Getting Started](./getting-started.md) and [Commands](./commands.md).

## Workflow Flow

`workflow.orq` demonstrates:

- typed aliases, entities, relations, events, commands, and enum stability;
- imported service cubes with `import "github.com/QaraLabs/OrqFlow/examples/orders-mini/cubes.orq" steps`;
- logical backends with import mapping through `backends { orders = order, legacy_order @default; pricing }`;
- receivers with timeouts, idempotency, optional returns, emitted events, and deprecation;
- service cubes with typed input/output, declared business errors, `on_error`, `on_fail`, and retry policy;
- explicit graph edges with `->`;
- loop gateway routes with `repeat` and `exit`;
- exclusive gateways and `if` shorthand with defaults;
- parallel gateway fan-out into separate execution tokens;
- inclusive gateway conditional fan-out with a default fallback;
- timer waits and receive waits;
- design-only task nodes;
- `kill` token terminals and `finish` request terminals;
- block colors, edge notes, and persisted modeler layout.

The active flow receives `CreateOrderReceiver`, validates the order with `steps.ValidateOrderV2`, prices it with `steps.PriceOrder`, passes through a loop gateway, routes known customers to a timer plus `ApproveOrderReceiverV2`, routes other usable orders through an automatic task, fans reviewed orders into audit and optional-notification tokens, and finishes through `done`. Invalid/no-data paths can kill a token through `skip_notify`; optional fan-out branches use `kill` as local branch terminals.

## Service Input And Context

Service cube execution posts to the backend service URL selected by the cube's logical `backend` name. The bundled example imports cubes from `github.com/QaraLabs/OrqFlow/examples/orders-mini/cubes.orq`, maps imported aliases `order` and `legacy_order` to the root runtime name with `orders = order, legacy_order @default`, routes order validation to the `orders` backend on `:18080`, and routes pricing to the `pricing` backend on `:18081` through `ORQFLOW_BACKENDS`. A same-project import can also be written as `import "cubes.orq" steps`. Workflows that omit both `backends` and `backend = ...` use the implicit default backend from `ORQFLOW_BACKEND_URL`. The runtime sends request metadata, the active execution, the block/topic/backend, typed `input`, and full workflow `context`. Service responses return an `output` object whose fields are merged into workflow context.

Each service request includes `Idempotency-Key: <requestId>:<executionId>:<blockId>`. Example backends should treat that key as the durable deduplication key for side effects.

Receive-message payloads are also merged into context. The runtime rejects top-level reserved system keys beginning with `_`.

## Demo Coverage

`task demo` checks the live system at a high level:

- `/healthz` and `/readyz`;
- active workflow read endpoint;
- active workflow OpenAPI document;
- invalid payload rejection;
- manual approval path through a waiting receive topic;
- straight-through automatic path;
- operator cancel action;
- operator search, runtime, logs, and topics endpoints;
- topic usage/deprecation output.

Successful output includes lines like:

```txt
Using OrqFlow API: http://127.0.0.1:17400
Active workflow commit: local:...
Manual request: ...
Manual request completed at revision ...
Auto request completed at revision ...
Cancelled request at revision ...
Topic usage and deprecation state:
- approve-order-receiver-v2 kind=receiver active=0 waiting=0 safeToRemove=true
Demo completed.
```

The exact request IDs, revisions, and commit display hash vary by run.
