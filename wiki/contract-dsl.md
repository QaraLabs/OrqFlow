# Contract DSL

`.orq` files describe domain contracts and workflow structure. The committed example is `examples/orders-mini/workflow.orq`.

## Validate And Generate

```bash
task generate
task check
task build
```

Direct compiler usage after `task build`:

```bash
./bin/orqc check --in examples/orders-mini/workflow.orq
./bin/orqc generate --in examples/orders-mini/workflow.orq --out examples/orders-mini/gen
./bin/orqc compatibility --old previous.orq --new examples/orders-mini/workflow.orq
```

## Top-Level Declarations

Supported top-level statements:

- `syntax = "orq/v1"`
- `package commerce.orders.v1`
- `option go_package = "module/path;package"`
- `import "path/to/file.orq" alias`
- `type Name = Target`
- `entity`, `type`, `event`, and `command` struct blocks
- `enum`
- `receiver`
- `cube`
- `flow`
- `layout`

The parser exposes keyword metadata for editor/LSP suggestions. Current DSL keywords include `syntax`, `package`, `option`, `import`, `type`, `entity`, `event`, `command`, `enum`, `receiver`, `cube`, `flow`, `layout`, `relation`, `accepts`, `returns`, `emits`, `backend`, `idempotency_key`, `timeout`, `input`, `output`, `error`, `retry`, `max_attempts`, `backoff`, `on_fail`, `on_error`, `receive`, `step`, `task`, `timer`, `kill`, `finish`, `exclusive`, `loop`, `if`, `repeat`, `exit`, `when`, `default`, `block`, `at`, `by`, `color`, and `note`.

Editor support is split between syntax grammars and `orqlsp`. VS Code uses the TextMate grammar in `editors/vscode/orqflow-syntax`; Zed uses the Tree-sitter grammar in `editors/tree-sitter-orq`. Both editor extensions use `orqlsp` for semantic diagnostics and navigation. See [Editor Support](./editors.md).

## Imports And Qualified Names

Imports use an explicit alias:

```orq
import "common/customer.orq" common
```

References can use qualified names such as `common.Customer` or `common.ValidateCustomer`. `orqcontract` resolves imported files and validates that qualified names use known import aliases. Runtime source metadata records the resolved source graph; multi-file graphs can use a `graph:<hash>` display identity.

## Types

Struct-like declarations share field syntax:

```orq
entity Order {
  id: UUID = 1
  customer_id: UUID = 2
  relation customer: Customer by customer_id -> Customer.id
}
```

Field tags are positive numbers and are part of the compatibility contract. Repeated fields can be written as `Type[]` or `[]Type`.

Known scalar metadata in the generator includes `uuid`, `string`, `bool`, `int`, `int32`, `int64`, `uint`, `uint32`, `uint64`, `float32`, `float64`, `decimal`, and `bytes`. `uuid` maps to `uuid.UUID` in native Go and string in protobuf. `decimal` maps to string.

`orqcontract.KebabName` is the shared source for topics, block IDs, receiver paths, and generated route names.

## Receivers

Receivers are integration entrypoints:

```orq
receiver ApproveOrderReceiverV2 {
  backend = orders
  accepts ApproveOrderV2
  timeout = 24h
}
```

`accepts` is required. `returns` is optional. A receiver without `returns` generates `HandleX(ctx, input) error` and returns `204 No Content` from generated HTTP/gateway handlers on success. Receivers can declare `backend`, `idempotency_key`, `timeout`, `emits`, and `@deprecated`.

The first `receive <Receiver>` in a flow declares the workflow entry receiver. A named receive step, `receive approval = ApproveOrderReceiverV2`, waits for a message on the receiver topic.

## Cubes

Cubes are service steps:

```orq
cube PriceOrder {
  backend = pricing
  input CreateOrder
  output Order
  on_fail -> skip_notify

  retry {
    max_attempts = 3
    backoff = 1s
  }
}
```

`input` and `output` are required. `backend` is an optional logical backend name resolved by runtime config; omitted means `default`. `retry` is runtime metadata. Declared business errors can route before generic fail/incident handling:

```orq
cube ValidateOrderV2 {
  input CreateOrder
  output CreateOrder

  error CustomerNotFound
  on_error CustomerNotFound -> skip_notify
}
```

Generated Go emits sentinel errors. The runtime recognizes generated error names like `ValidateOrderV2.CustomerNotFound`.

## Flow Blocks

Supported flow blocks:

- `receive <Receiver>`: workflow entry receiver.
- `receive <name> = <Receiver>`: wait for a receive message.
- `step <name> = <Cube>`: execute a service cube topic.
- `timer <name> = <duration>`: wait for a duration such as `1s`, `5m`, or `24h`.
- `task <name>`: design-only no-op runtime block.
- `kill <name>`: terminate the current token.
- `finish <name>`: complete the whole request and cancel other active tokens.
- `exclusive <name> { ... }`: ordered conditional routes with exactly one default.
- `if <name> when <condition> { ... }`: shorthand exclusive gateway.
- `loop <name> { ... }`: explicit loop gateway with repeat and exit routes.
- `returns <step.output>`: flow return metadata.

Linear blocks can use explicit targets and edge notes:

```orq
step validate_v2 = ValidateOrderV2 color blue -> price note "Validate request before pricing"
timer approval_timer = 1s color amber -> approval_v2
```

Supported colors are `white`, `black`, `blue`, `green`, `amber`, and `purple`.

## Gateways

Exclusive gateways evaluate non-default routes in declaration order. The first true condition wins; otherwise the default route is used.

```orq
exclusive route_order color purple {
  when customer_id == "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa" -> approval_timer
  when items != null -> auto_approve
  default -> skip_notify
}
```

`if` is shorthand for the same exclusive gateway shape:

```orq
if finish_route when customer_id != "" color purple {
  -> done note "Valid customer reaches global finish"
  default -> impossible
}
```

Loops are the supported way to create cycles:

```orq
loop reprice_loop color purple {
  repeat when status == "retry" -> price
  exit default -> route_order
}
```

Loop validation requires at least one `repeat`, at least one `exit`, and exactly one default route.

## Conditions

Conditions are small and side-effect-free. Supported expressions:

- paths such as `customer_id`, `items`, `price.output.total`, `request.requestId`;
- literals: strings, numbers, booleans, `null`;
- operators: `==`, `!=`, `>`, `>=`, `<`, `<=`, `&&`, `||`, `!`;
- parentheses for grouping.

Functions and scripts are not supported.

## Layout Blocks

The local modeler stores coordinates in top-level layout blocks:

```orq
layout CreateOrderFlow {
  block start at 0,0
  block validate-v2 at 520,0
  block done at 1560,0
}
```

The modeler rewrites only layout coordinates and preserves non-layout source content. See [Modeler](./modeler.md).

## Validation Split

Validation is intentionally split:

- `packages/go/orqcontract` validates DSL shape: syntax/package, duplicate declarations, field tags, imports, named types, receiver/cube type references, route shape, loops, layouts, and compatibility checks.
- `apps/backend/internal/workflow` converts the contract into runtime graph metadata and validates runtime graph behavior: start/finish shape, reachable blocks, executable block semantics, graph cycles, payload schemas, context mutation, timers, gateways, and runtime validation issues.

`.orq` parsing/validation/generation changes should include focused tests, then `task generate`.

## Go Generation

Contracts that generate Go code declare:

```orq
option go_package = "github.com/QaraLabs/OrqFlow/examples/orders-mini/gen/ordersv1;ordersv1"
```

`orqc generate` writes:

- native Go types, receiver interfaces, cube interfaces, client/server helpers, gRPC bridge helpers, and embedded source;
- `rpc/contract.proto`;
- `rpc/contract.pb.go`;
- `rpc/contract_grpc.pb.go`;
- `rpc/contract.pb.gw.go`;
- `rpc/contract.gateway.yaml`;
- `rpc/contract.swagger.json`.

Generated receiver servers expose JSON routes such as `POST /receivers/create-order-receiver`, unary gRPC methods, grpc-gateway routes using the same receiver paths, and Swagger JSON via the generated helper.

See [Go And Generation](../docs/agents/go-and-generation.md).

## Contract Evolution

Published workflows are immutable runtime snapshots. The internal pin is `workflowSnapshotId`; `commitHash` and `shortCommitHash` are display/source metadata. A request stores both and advances with its pinned snapshot even after new deployments.

Changing a workflow requires a new deployment through `orqflow deploy` or `POST /api/v1/deployments`. New requests use the active deployed snapshot; old requests continue on their stored snapshot.

Safe changes:

- Move layout blocks.
- Add new fields with new positive tags.
- Add enum values with new numbers.
- Add receivers, cubes, flows, and graph branches.
- Remove a deprecated cube or receiver from the active flow while keeping its declaration and backend handler.

Breaking changes that require a new V2 declaration:

- Change cube `input` or `output`.
- Change receiver `accepts` or `returns`.
- Delete or rename a cube, receiver, topic, flow, or flow step that may be used by published snapshots.
- Delete or change a field tag, field type, repeated marker, or enum number.

Use `@deprecated(reason="Use ...V2")` on old declarations and keep backend handlers until `/api/v1/operator/topics` reports `safeToRemove: true`.

See [Runtime and Storage](./runtime-storage.md) for snapshot lifecycle and request pinning.
