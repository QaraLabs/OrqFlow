# Orders Mini Example

Self-contained OrqFlow example with a workflow contract, generated Go package, and tiny receiver backend.

## Files

- `workflow.orq`: source `.orq` workflow contract.
- `gen/ordersv1`: generated Go SDK/server/types package.
- `gen/ordersv1/rpc`: generated protobuf, gRPC, grpc-gateway, and Swagger artifacts.
- `backend.go`: receiver backend using the generated package.
- `cmd/run-demo`: Go API driver that creates requests and moves them through the workflow.

## Regenerate

```bash
task generate
```

The internal contract generation task writes code into `examples/orders-mini/gen`.

## Run

```bash
task example
```

The example prepares local runtime files, asks whether to refresh `.env` from `.env.example`, stops any old local OrqFlow example processes, validates `workflow.orq` plus runtime backend env, starts the runtime without an active workflow, deploys the current local contract with `orqflow deploy --local`, then starts the receiver backend and web UI with `npm-run-all2`. Answer `n` to keep `.env` unchanged and continue startup. The process still loads `.env.example` defaults first and overlays an existing `.env` when present. Use `task example APPROVE=y` when you want to refresh `.env` without a prompt. Use `task clean APPROVE=y` first when you want to reset local Postgres data in the Compose volume and recreate the example from scratch. The receiver exposes active and deprecated topics side-by-side:

```txt
POST /receivers/create-order-receiver
POST /receivers/approve-order-receiver      # deprecated v1 handler, kept for pinned old requests
POST /receivers/approve-order-receiver-v2   # active v2 handler
```

The same generated package can register a gRPC receiver service with reflection through `server.NewGRPCServer()` and create a grpc-gateway handler with `ordersv1.NewGateway(ctx, grpcEndpoint)`. The gateway preserves the receiver HTTP paths and serves generated Swagger JSON at `/swagger.json`.

`workflow.orq` demonstrates the compatibility policy: `ValidateOrder` and `ApproveOrderReceiver` are deprecated but still generated, while the active flow imports `ValidateOrderV2` and `PriceOrder` from `github.com/QaraLabs/OrqFlow/examples/orders-mini/cubes.orq` as `steps` and uses `ApproveOrderReceiverV2`. Because that import points at the same repository, local runs resolve it from this checkout; contracts in the same project can also use a relative path such as `import "cubes.orq" steps`.

It also acts as the OrqFlow feature showcase: imports, typed entities/events/commands, aliases, entity relations, enum stability, logical backends through `backends { orders = order, legacy_order @default; pricing }`, receiver timeouts/idempotency, service cubes, typed cube errors with `on_error` routes, cube `on_fail`, cube retry policy, loop gateway routes, parallel fan-out, inclusive conditional fan-out, timer wait, receive wait, task blocks, exclusive gateways with default routes, `if` shorthand with an explicit `default` route, edge annotations, colors, kill/finish terminals, deprecated declarations, commit-pinned topics, and modeler layout.

## Drive the Example

Start the example first:

```bash
task example APPROVE=y
```

Then in another terminal run:

```bash
task demo
```

The demo checks runtime health/readiness, validates the OpenAPI endpoint, confirms invalid input is rejected, creates a manual approval request, waits for the `approve-order-receiver-v2` receive topic, sends approval payload, waits for completion, creates a straight-through request, cancels a request through the operator API, checks operator search/runtime/log endpoints, and prints `/api/v1/operator/topics` deprecation/safe-to-remove state.

You can also run only the receiver backend:

```bash
go run ./examples/orders-mini
```
