# Contract DSL

`.orq` files describe domain contracts and workflow structure. The committed example is `examples/orders-mini/workflow.orq`.

## Validate And Generate

```bash
task check
task build
```

## Editor Support

The repository includes a local editor integration for `.orq` files:

- VS Code: `editors/vscode/orqflow-syntax` provides TextMate highlighting and starts `orqlsp`.

`task build` builds `bin/orqlsp`. VS Code will use the workspace `bin/orqlsp` when present.

Direct compiler usage after `task build`:

```bash
./bin/orqc check --in examples/orders-mini/workflow.orq
./bin/orqc generate --in examples/orders-mini/workflow.orq --out examples/orders-mini/gen
./bin/orqc compatibility --old previous.orq --new examples/orders-mini/workflow.orq
```

## Go Generation

Contracts that generate Go code declare:

```orq
option sdk = "go"
option go_package = "github.com/QaraLabs/OrqFlow/examples/orders-mini/gen/ordersv1;ordersv1"
```

The generator writes native Go types, receiver interfaces, the existing JSON HTTP client/server helpers, and a protobuf transport subpackage under the selected `--out` directory. The protobuf subpackage contains `contract.proto`, generated gRPC code, a grpc-gateway reverse proxy, and `contract.swagger.json`.

Generated receiver servers expose:

- legacy JSON routes such as `POST /receivers/create-order-receiver`
- unary gRPC methods on a generated receiver service, with reflection enabled by `NewGRPCServer`
- HTTP/JSON gateway routes using the same receiver paths
- Swagger JSON served by the generated gateway helper at `/swagger.json`.

The first transport implementation uses standard `google.golang.org/grpc` plus `grpc-gateway`. ConnectRPC can be added later from the same generated `.proto` if browser/gRPC-Web clients become a primary target.

Deprecated declarations are still generated. Generated Go symbols include `Deprecated:` comments so existing backend handlers remain registered while operators drain old pinned requests.

Receivers must declare `accepts`; `returns` is optional. A receiver without `returns` generates `HandleX(ctx, input) error`, a client method returning only `error`, and a server route that returns `204 No Content` on success. In a workflow receive block, that means the accepted payload is merged into request context and previous context stays available for downstream steps.

Flow generation only creates Go fields for executable service cubes and receive steps. Design-only tasks, gateways, `kill`, and `finish` are runtime/modeler graph nodes and do not generate cube fields.

Cube retry policy is runtime metadata, not generated Go API surface. The runtime retries failed service topic execution before creating an incident:

```orq
cube PriceOrder {
  input CreateOrder
  output Order

  retry {
    max_attempts = 3
    backoff = 1s
  }
}
```

Cubes can also declare typed business errors. The generator emits Go sentinel errors, and the runtime can route declared errors before generic retry/incident handling:

```orq
cube ValidateOrder {
  input CreateOrder
  output CreateOrder

  error CustomerNotFound
  error ProductNotFound
  on_error CustomerNotFound -> reject_order
  on_error ProductNotFound -> reject_order
}
```

Service handlers return the generated error name, for example `ValidateOrder.CustomerNotFound`. Declared errors are treated as business outcomes: `on_error` routes first, then `on_fail`, then request failure. Undeclared service failures still follow retry and incident behavior.

## Flow Graph

Flows are graph-shaped. Each non-terminal block emits one or more outgoing edges. A linear flow can still omit explicit targets:

```orq
flow CreateOrderFlow {
  receive CreateOrderReceiver
  step validate = ValidateOrder
  step price = PriceOrder
  finish done
}
```

Use `->` to target a block explicitly and `note` to attach edge text shown by the modeler:

```orq
step validate = ValidateOrder color blue -> price note "Validate request before pricing"
receive approval = ApproveOrderReceiver color amber -> review_note note "Operator approved"
task review_note color amber -> done note "Ready to finish"
```

Supported block colors are presentation metadata only:

```txt
white, black, blue, green, amber, purple
```

The default color is `white`.

## Block Kinds

- `receive <Receiver>`: declares the entry receiver when unnamed.
- `receive <name> = <Receiver>`: waits for a message on the receiver topic.
- `step <name> = <Cube>`: executes a service cube topic.
- `timer <name> = <duration>`: waits for a duration such as `1s`, `5m`, or `24h` before following its outgoing edge.
- `task <name>`: design-only no-op task.
- `kill <name>`: terminates only the current token.
- `finish <name>`: completes the whole request and cancels other tokens.
- `exclusive <name> { ... }`: exclusive gateway with ordered conditional routes and exactly one default route.
- `if <name> when <condition> { ... }`: shorthand exclusive gateway with the condition on its non-default route and an explicit `default` route.
- `loop <name> { ... }`: explicit loop gateway with at least one `repeat` route and at least one `exit` route.

Service retry and timer waits are persisted in request execution state. The background runner advances them when their retry backoff or timer duration has elapsed.

## Exclusive Routes

Exclusive gateways evaluate non-default routes in declaration order. The first true condition wins. If none match, the default route is used.

```orq
exclusive route_order color purple {
  when customer_id != "" -> approval note "Known customer requires approval"
  when items != null -> auto_approve note "Fallback automated path"
  default -> skip_notify note "No usable order data"
}
```

Validation rejects an exclusive gateway without exactly one default route or with a non-default route missing a condition.

`if` is shorthand for the same visible exclusive gateway shape:

```orq
if finish_route when customer_id != "" color purple {
  -> done note "Valid customer reaches global finish"
  default -> impossible note "Defensive token-only terminal"
}
```

## Loop Routes

Loops are the only supported way to create a cycle in a workflow graph. Ordinary backward edges are still rejected as accidental cycles.

```orq
loop reprice_loop color purple {
  repeat when status == "retry" -> price note "Re-run pricing"
  exit default -> route_order note "Continue with accepted price"
}
```

Validation rejects a loop without at least one `repeat` route, without at least one `exit` route, without exactly one default route, or when every exit route stays inside the same cycle. OrqFlow checks that an exit path exists; it does not try to prove that runtime data will eventually satisfy a specific exit condition.

## Conditions

Conditions are intentionally small and side-effect-free. Supported expressions:

- paths such as `customer_id`, `items`, `price.output.total`, `request.requestId`.
- literals: strings, numbers, booleans, `null`.
- operators: `==`, `!=`, `>`, `>=`, `<`, `<=`, `&&`, `||`, `!`.
- parentheses for grouping.

Functions and scripts are not supported.

## Layout Blocks

The local modeler stores UI coordinates in top-level layout blocks:

```orq
layout CreateOrderFlow {
  block start at 0,0
  block validate at 520,0
  block price at 1040,0
  block done at 1560,0
}
```

The modeler rewrites coordinates and preserves the rest of the workflow source.

## Contract Evolution

Published workflows are immutable runtime snapshots identified by the deployed git commit hash. A request stores the workflow commit it was created on, and runtime advancement uses that pinned snapshot for service dispatch, receive messages, gateways, and terminal blocks.

This means adding a cube, moving cubes, changing edges, or changing receive topics affects only new requests created after the updated contract is published. Existing active requests continue on their original graph and can finish without being silently moved to the new pipeline.

Changing a workflow requires a new deployment through `orqflow deploy` or `POST /api/v1/deployments`. There is no file watcher; new requests use the active deployed workflow snapshot, while old requests keep their stored `workflowCommitHash`.

Compatibility rules:

- Layout coordinates are presentation-only and can change freely.
- Step names become stable block IDs; do not reuse an existing step name for a different business meaning.
- Additive graph changes are safe for future requests because old requests stay pinned.
- Existing fields, enum values, receivers, cubes, and step names should remain stable unless you intentionally create a new contract line.
- Moving an existing active request to a newer graph should be an explicit migration with a dry-run/preflight, not automatic publish behavior.

## Backward Compatibility Policy

The stable compatibility point is the generated topic: receiver names generate `receivers/<topic>` routes, and cube names generate service dispatch topics. Do not change an existing topic's payload contract in place.

Safe changes:

- Move layout blocks.
- Add new fields with new positive tags.
- Add new enum values with new numbers.
- Add new receivers, cubes, flows, and graph branches.
- Remove a deprecated cube or receiver from the active flow while keeping its declaration and backend handler.

Breaking changes that require a new V2 declaration:

- Change cube `input` or `output`.
- Change receiver `accepts` or `returns`.
- Delete or rename a cube, receiver, topic, flow, or flow step that may be used by published snapshots.
- Delete or change a field tag, field type, field repeated marker, or enum number.

Use `@deprecated(reason="Use ...V2")` on old declarations and create a new declaration for the changed API:

```orq
receiver ApproveOrderReceiver {
  @deprecated(reason="Use ApproveOrderReceiverV2")
  accepts ApproveOrder
  returns OrderCreated
}

receiver ApproveOrderReceiverV2 {
  accepts ApproveOrderV2
}

cube ValidateOrder {
  @deprecated(reason="Use ValidateOrderV2")
  input CreateOrder
  output CreateOrder

  error CustomerNotFound
  on_error CustomerNotFound -> reject_order
}

cube ValidateOrderV2 {
  input CreateOrder
  output CreateOrder

  error CustomerNotFound
  on_error CustomerNotFound -> reject_order
}
```

Old requests execute against their pinned DB workflow snapshot and can still wait on old topics. New requests use the active graph. Keep deprecated declarations and backend handlers until `/api/v1/operator/topics` reports `safeToRemove: true` for the old topic.
