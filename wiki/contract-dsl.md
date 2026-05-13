# Contract DSL

`.orq` files describe a workflow contract: domain schema, generated integration APIs, runtime backend routing, workflow graph, retry/error behavior, and modeler layout. The committed reference example is `examples/orders-mini/workflow.orq`.

## Validate And Generate

Prefer the positional CLI forms:

```bash
./bin/orqc check examples/orders-mini/workflow.orq
./bin/orqc generate examples/orders-mini/workflow.orq examples/orders-mini/gen
./bin/orqc compatibility previous.orq examples/orders-mini/workflow.orq
orqflow validate examples/orders-mini/workflow.orq --runtime-env
```

Legacy flag forms still work for compatibility:

```bash
./bin/orqc check --in examples/orders-mini/workflow.orq
./bin/orqc generate --in examples/orders-mini/workflow.orq --out examples/orders-mini/gen
./bin/orqc compatibility --old previous.orq --new examples/orders-mini/workflow.orq
orqflow validate --workflow examples/orders-mini/workflow.orq --runtime-env
```

`task generate` validates and regenerates committed local outputs. `task example` runs a preflight before starting processes: it validates the example `.orq` file and checks runtime environment backend configuration.

## File Shape

Supported top-level declarations:

- `syntax = "orq/v1"`
- `package commerce.orders.v1`
- `option go_package = "module/path;package"`
- `import "path/to/file.orq" alias`
- `backends { ... }`
- `type Name = Target` aliases and `type Name { ... }` payload structs
- `entity`, `event`, `command`, and `enum` schema declarations
- `receiver`
- `cube`
- `flow`
- `layout`

Most statements do not require semicolons. The DSL uses braces for blocks, `name: Type = tag` for fields, `-> target` for graph edges, and `@attribute(...)` for declaration metadata such as deprecation.

Minimal workflow:

```orq
syntax = "orq/v1"
package commerce.orders.v1

command CreateOrder {
  customer_id: uuid = 1
}

event OrderCreated {
  order_id: uuid = 1
}

receiver CreateOrderReceiver {
  accepts CreateOrder
  returns OrderCreated
}

flow CreateOrderFlow {
  receive CreateOrderReceiver
  finish done
}
```

## Syntax, Package, Options, Imports

Every contract starts with the language version and package:

```orq
syntax = "orq/v1"
package commerce.orders.v1
```

Generation options are explicit top-level assignments. Go generation uses the same `module/path;package` convention as protobuf generators:

```orq
option go_package = "github.com/QaraLabs/OrqFlow/examples/orders-mini/gen/ordersv1;ordersv1"
```

Imports require an alias, and references use the alias as a qualifier:

```orq
import "github.com/QaraLabs/OrqFlow/examples/orders-mini/cubes.orq" steps

flow CreateOrderFlow {
  receive CreateOrderReceiver
  step validate = steps.ValidateOrderV2 -> done
  finish done
}
```

`orqcontract` resolves imported files, validates alias usage, and records source graph metadata. Imports from another repository use Go-style `repo/path/to/file.orq`, for example `github.com/QaraLabs/OrqFlow/examples/orders-mini/cubes.orq`, with an optional `@ref`. The resolver supports GitHub, GitLab, Bitbucket, Forgejo-compatible hosts such as Codeberg, and other Git hosts reachable over HTTPS. For nested GitLab/Forgejo groups, put `@ref` on the repo segment when the repo boundary would otherwise be ambiguous, for example `gitlab.com/group/subgroup/project@main/contracts/order.orq`. Imports from the same project may also use a relative path such as `import "cubes.orq" steps`.

## Backends

Backends are logical service pools used by receivers and cubes. The final DSL uses a top-level `backends` block:

```orq
backends {
  orders @default
  pricing
}
```

`@default` marks the backend used when a receiver or cube omits `backend = ...`. If a workflow names multiple backends, mark the intended default or set `backend = ...` on every receiver and cube.

Imported cubes keep the backend names from their source file. The importing contract can map those source names to local runtime names with `<local> = <imported>`:

```orq
import "github.com/QaraLabs/OrqFlow/examples/orders-mini/cubes.orq" steps

backends {
  orders = order, legacy_order @default
  pricing
}

flow CreateOrderFlow {
  receive CreateOrderReceiver
  step validate = steps.ValidateOrderV2 -> price
  step price = steps.PriceOrder -> done
  finish done
}
```

Here `steps.ValidateOrderV2` may declare `backend = order` in the imported contract, while the root workflow stores and validates the runtime backend as `orders`. Multiple aliases can point to the same local backend, so `legacy_order` also resolves to `orders`. If an imported contract uses backend `order`, the root contract must either declare `order` as its own backend or map it with an entry such as `orders = order`; otherwise validation fails.

Receivers and cubes select a backend by name:

```orq
receiver CreateOrderReceiver {
  backend = orders
  accepts CreateOrder
}

cube PriceOrder {
  backend = pricing
  input CreateOrder
  output Order
}
```

No-backend and single-backend workflows do not need a `backends` block. If there is no `backends` block and no declaration sets `backend = ...`, the workflow has one implicit default backend. Runtime service execution uses `ORQFLOW_BACKEND_URL` for that default backend.

Use `ORQFLOW_BACKENDS` only when the contract names multiple logical backends:

```bash
ORQFLOW_BACKENDS='{"orders":"http://127.0.0.1:18080","pricing":"http://127.0.0.1:18081"}'
```

Compatibility note: older drafts used a reserved `enum Backend` declaration. New contracts should use `backends { orders @default; pricing }` or a mapping such as `backends { orders = order, legacy_order @default; pricing }`; `enum Backend` is not the final backend declaration shape.

## Aliases And Types

Aliases give domain names to scalar or imported types:

```orq
type UUID = uuid
type Money = decimal
type CustomerID = UUID
```

Payload structs use the same field syntax as entities, events, and commands:

```orq
type CreateOrderItem {
  product_id: UUID = 1
  quantity: int32 = 2
}
```

Fields use positive numeric tags. Tags are part of the compatibility contract: add new fields with new tags, but do not reuse, renumber, or change existing tags after publishing.

Repeated fields can be written as `Type[]` or `[]Type`:

```orq
command CreateOrder {
  items: CreateOrderItem[] = 1
  tags: []string = 2
}
```

Common scalar metadata includes `uuid`, `string`, `bool`, `int`, `int32`, `int64`, `uint`, `uint32`, `uint64`, `float32`, `float64`, `decimal`, and `bytes`. `uuid` maps to `uuid.UUID` in native Go and string in protobuf. `decimal` maps to string for stable wire representation.

## Entities, Events, Commands, Enums

Entities describe durable domain objects. `relation` documents joins for generated metadata and modeler context:

```orq
entity Order {
  id: UUID = 1
  customer_id: UUID = 2
  status: OrderStatus = 3
  relation customer: Customer by customer_id -> Customer.id
}
```

Events are facts emitted by receivers or cubes and recorded by the runtime:

```orq
event OrderCreated {
  order_id: UUID = 1
  total: Money = 2
}
```

Commands are inbound API messages, typically receiver input:

```orq
command ApproveOrder {
  approved_by: UUID = 1
  approved: bool = 2
  comment: string = 3
}
```

Enums are stable numbered value sets. Add new values with new numbers; do not renumber existing values:

```orq
enum OrderStatus {
  pending = 0
  paid = 1
  cancelled = 2
}
```

`orqcontract.KebabName` is the shared source for generated topics, block IDs, receiver paths, and route names. For example, `ApproveOrderReceiverV2` becomes `approve-order-receiver-v2`.

## Receivers

Receivers are integration entrypoints. Generated Go code creates typed interfaces, function adapters, HTTP routes, gRPC methods, grpc-gateway routes, and clients:

```orq
receiver CreateOrderReceiver {
  backend = orders
  accepts CreateOrder
  returns OrderCreated
  emits OrderCreated

  idempotency_key = customer_id
  timeout = 5s
}
```

`accepts` is required. `returns` is optional. A receiver without `returns` generates a handler that returns no response body and maps successful HTTP/gateway calls to `204 No Content`.

Receiver fields:

- `backend = name`: logical service pool; omit it for the default backend.
- `accepts Type`: input command or payload type.
- `returns Type`: optional response type.
- `emits Event`: event metadata for runtime/operator visibility.
- `idempotency_key = path`: input field path used for receiver idempotency.
- `timeout = 24h`: receive wait timeout metadata.
- `@deprecated(reason="...")`: compatibility metadata.

The first `receive ReceiverName` in a flow declares the workflow entry receiver. A named receive step waits for a later message on that receiver topic:

```orq
flow CreateOrderFlow {
  receive CreateOrderReceiver
  receive approval = ApproveOrderReceiverV2 -> done
  finish done
}
```

## Cubes

Cubes are service tasks. They declare typed input/output and the backend topic the runtime calls through `/services/{topic}`:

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

`input` and `output` are required. `backend` is optional and resolves to the default backend when omitted. `on_fail` routes generic service failures to a workflow block instead of leaving the execution incident-only.

## Retry And Errors

Retry policy is runtime metadata for cube execution:

```orq
retry {
  max_attempts = 3
  backoff = 1s
}
```

Declared business errors can route before generic fail handling:

```orq
cube ValidateOrderV2 {
  input CreateOrder
  output CreateOrder

  error CustomerNotFound
  error ProductNotFound
  on_error CustomerNotFound -> skip_notify
  on_error ProductNotFound -> skip_notify
}
```

Generated Go emits typed/sentinel errors for declared business errors. The runtime recognizes generated error names such as `ValidateOrderV2.CustomerNotFound` and follows the matching `on_error` edge.

Use `on_error` for expected business outcomes and `on_fail` for unexpected service failures, transport failures, or undeclared errors.

## Flow Blocks

Flows define the executable graph:

```orq
flow CreateOrderFlow {
  receive CreateOrderReceiver
  step validate = ValidateOrderV2 -> price
  step price = PriceOrder -> route_order
  finish done
}
```

Supported blocks:

- `receive Receiver`: workflow entry receiver.
- `receive name = Receiver`: wait for a receive message after the request has started.
- `step name = Cube`: execute a service cube topic.
- `timer name = duration`: wait for a duration such as `1s`, `5m`, or `24h`.
- `task name`: design-only no-op runtime block.
- `kill name`: terminate the current token.
- `finish name`: complete the whole request and cancel other active tokens.
- `exclusive name { ... }`: ordered conditional gateway with one `default`.
- `if name when condition { ... }`: shorthand exclusive gateway.
- `loop name { ... }`: explicit cycle gateway with `repeat` and `exit` routes.
- `parallel name { ... }`: split into one execution token per outgoing route.
- `inclusive name { ... }`: split into every matching conditional route, with one `default` fallback.
- `returns step.output`: flow return metadata.

Linear blocks can define color, target, and edge note inline:

```orq
step validate_v2 = ValidateOrderV2 color blue -> price note "Validate request before pricing"
timer approval_timer = 1s color amber -> approval_v2 note "Short SLA timer"
task auto_approve color green -> review_note note "Straight-through path"
kill skip_notify color black
finish done color green
```

Supported block colors are `white`, `black`, `blue`, `green`, `amber`, and `purple`.

## Gateways And Conditions

Exclusive gateways evaluate non-default routes in declaration order. The first true condition wins; otherwise the default route is used:

```orq
exclusive route_order color purple {
  when customer_id == "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa" -> approval_timer
  when items != null -> auto_approve
  default -> skip_notify
}
```

`if` is shorthand for a one-condition exclusive gateway. Include a `default` route so the graph always has a deterministic fallback:

```orq
if finish_route when customer_id != "" color purple {
  -> done note "Valid customer reaches global finish"
  default -> impossible note "Defensive token-only terminal"
}
```

Loops are the supported way to create cycles:

```orq
loop reprice_loop color purple {
  repeat when status == "retry" -> price note "Re-run pricing"
  exit default -> route_order note "Accepted price continues"
}
```

Loop validation requires at least one `repeat`, at least one `exit`, and exactly one default route.

Parallel gateways create independent execution tokens for every outgoing route. Routes are unconditional arrow routes; conditions and defaults are rejected because all branches always start:

```orq
parallel post_review_fanout color purple {
  -> audit_order note "Always audit reviewed orders"
  -> optional_notify note "Evaluate optional notification branches"
}
```

Parallel validation requires at least two routes and each target may appear only once.

Inclusive gateways evaluate all non-default routes. Every true route starts a separate execution token. If none match, the single default route is used:

```orq
inclusive optional_notify color purple {
  when items != null -> send_notification note "Notify when order has line items"
  when customer_id == "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa" -> loyalty_note
  default -> no_optional_notify note "No optional notification work"
}
```

Inclusive validation requires at least one conditional route, exactly one default route, and unique targets. Inclusive gateways are split-only: they do not imply a join or wait for sibling branches.

Conditions are small, side-effect-free expressions:

- paths such as `customer_id`, `items`, `price.output.total`, and `request.requestId`;
- literals: strings, numbers, booleans, and `null`;
- operators: `==`, `!=`, `>`, `>=`, `<`, `<=`, `&&`, `||`, and `!`;
- parentheses for grouping.

Functions and scripts are not supported in conditions.

## Timers, Receive Waits, Tasks, Kill, Finish

Use timers for delayed continuation:

```orq
timer approval_timer = 24h -> approval
```

Use named receive waits when the workflow pauses for an external callback:

```orq
receive approval = ApproveOrderReceiverV2 -> done
```

Use `task` when the flow needs a visible design or operator step that does not call a service:

```orq
task review_note color amber -> finish_route
```

Use `kill` to stop one token and `finish` to complete the full request:

```orq
kill impossible
finish done
```

`finish` cancels other active tokens for the request, including tokens created by parallel or inclusive gateways. `kill` is token-local and is useful for dead branches, optional notifications, or defensive fallbacks.

## Layout

The local modeler stores coordinates in top-level layout blocks:

```orq
layout CreateOrderFlow {
  block start at 0,0
  block validate-v2 at 520,0
  block done at 1560,0
}
```

Block names use generated block IDs, usually kebab-case. The modeler rewrites layout coordinates and edge notes while preserving non-layout source content. See [Modeler](./modeler.md).

## Deprecation

Use `@deprecated(reason="...")` to keep old generated topics available while moving active flows to newer declarations:

```orq
receiver ApproveOrderReceiver {
  @deprecated(reason="Use ApproveOrderReceiverV2")
  accepts ApproveOrder
}

cube ValidateOrder {
  @deprecated(reason="Use ValidateOrderV2")
  input CreateOrder
  output CreateOrder
}
```

Deprecated receivers and cubes are still generated and can still serve old pinned snapshots. The operator topic view reports usage and safe-to-remove state so old declarations can be removed only after old requests drain.

## Validation Split

Validation is intentionally split:

- `packages/go/orqcontract` validates DSL shape: syntax/package, duplicate declarations, field tags, imports, named types, backends, receiver/cube type references, route shape, loops, layouts, and compatibility checks.
- `apps/backend/internal/workflow` converts the contract into runtime graph metadata and validates runtime graph behavior: start/finish shape, reachable blocks, executable block semantics, graph cycles, payload schemas, context mutation, timers, gateways, and runtime validation issues.

`.orq` parsing/validation/generation changes should include focused tests and then `task generate`.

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

Generated receiver servers expose JSON routes such as `POST /receivers/create-order-receiver`, unary gRPC methods, grpc-gateway routes using the same receiver paths, and Swagger JSON through the generated helper.

See [Go And Generation](../docs/agents/go-and-generation.md).

## Compatibility Notes

Published workflows are immutable runtime snapshots. The internal pin is `workflowSnapshotId`; `commitHash` and `shortCommitHash` are display/source metadata. A request stores both and advances with its pinned snapshot even after new deployments.

Changing a workflow requires a new deployment through `orqflow deploy` or `POST /api/v1/deployments`. New requests use the active deployed snapshot; old requests continue on their stored snapshot.

Safe changes:

- Move layout blocks.
- Add new fields with new positive tags.
- Add enum values with new numbers.
- Add backend names, receivers, cubes, flows, and graph branches.
- Add retry, error, event, idempotency, timeout, color, or note metadata when it does not change existing handler signatures.
- Remove a deprecated cube or receiver from the active flow while keeping its declaration and backend handler for old pinned snapshots.

Breaking changes that require a new V2 declaration:

- Change cube `input` or `output`.
- Change receiver `accepts` or `returns`.
- Delete or rename a cube, receiver, topic, flow, or flow step that may be used by published snapshots.
- Delete or change a field tag, field type, repeated marker, or enum number.
- Rename or remove a backend used by published snapshots.
