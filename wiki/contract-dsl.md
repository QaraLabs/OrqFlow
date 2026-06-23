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
  start CreateOrderReceiver -> done
  end ok done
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
  start CreateOrderReceiver -> validate
  call validate steps.ValidateOrderV2 -> done
  end ok done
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
  start CreateOrderReceiver -> validate
  call validate steps.ValidateOrderV2 -> price
  call price steps.PriceOrder -> done
  end ok done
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
- `timeout = 24h`: receiver-message wait timeout metadata.
- `@deprecated(reason="...")`: compatibility metadata.

`start ReceiverName` declares the workflow entry receiver. `wait name ReceiverName timeout duration` waits for a later message on that receiver topic:

```orq
flow CreateOrderFlow {
  start CreateOrderReceiver -> approval
  wait approval ApproveOrderReceiverV2 timeout 24h -> done
  end ok done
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
  start CreateOrderReceiver -> validate
  call validate ValidateOrderV2 -> price
  call price PriceOrder -> route_order
  end ok done
}
```

Supported blocks:

- `start Receiver`: workflow entry receiver. Each flow must declare exactly one.
- `call name Cube`: execute a cube service topic.
- `task name TaskContract`: create a pending OrqFlow task that can be completed from the web UI or task completion API.
- `wait name Receiver timeout duration`: wait for a receiver message after the request has started.
- `wait name duration`: wait for a duration such as `1s`, `5m`, or `24h`.
- `choose name { ... }`: ordered conditional route with one `default`.
- `choose name mode many { ... }`: start every matching conditional route, with `default` only if none match.
- `fork name { ... }`: split into one execution token per outgoing route.
- `join name wait all|any|quorum N { ... }`: wait for branch arrivals.
- `race name { ... }`: route to the first completed wait or timer case.
- `repeat name timeout duration -> target { ... }`: bounded loop with delayed `again` routes and exit routes.
- `end ok|failure|cancel name`: terminal request outcome.

Linear blocks can define color, target, and edge note inline:

```orq
call validate_v2 ValidateOrderV2 color blue -> price note "Validate request before pricing"
wait approval_timer 1s color amber -> approval_v2 note "Short SLA timer"
task auto_approve ReviewOrder mode auto color green -> review_note note "Straight-through path"
end failure skip_notify
end ok done returns price.output
```

Supported block colors are `white`, `black`, `blue`, `green`, `amber`, and `purple`.

## Routing And Conditions

`choose` evaluates non-default routes in declaration order. The first true condition wins; otherwise the default route is used:

```orq
choose route_order color purple {
  when customer_id == "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa" -> approval_timer
  when items != null -> auto_approve
  default -> skip_notify
}
```

`repeat` is the only supported way to create cycles. It must declare a timeout target, and every repeat edge must include an `after` delay so the runtime cannot hot-spin:

```orq
repeat reprice_loop timeout 2m -> pricing_timeout color purple {
  again when status == "retry" after 1s -> price note "Re-run pricing"
  exit default -> route_order note "Accepted price continues"
}
```

Repeat validation requires at least one `again`, at least one `exit`, exactly one default exit, a timeout, and an `after` delay on every `again` route.

`fork` creates independent execution tokens for every outgoing route. Routes are unconditional arrow routes; conditions and defaults are rejected because all branches always start:

```orq
fork post_review_fanout color purple {
  -> audit_order note "Always audit reviewed orders"
  -> optional_notify note "Evaluate optional notification branches"
}
```

Fork validation requires at least two routes.

`choose mode many` evaluates all non-default routes. Every true route starts a separate execution token. If none match, the single default route is used:

```orq
choose optional_notify mode many color purple {
  when items != null -> send_notification note "Notify when order has line items"
  when customer_id == "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa" -> loyalty_note
  default -> no_optional_notify note "No optional notification work"
}
```

`choose mode many` validation requires at least one conditional route and exactly one default route.

Conditions are small, side-effect-free expressions:

- paths such as `customer_id`, `items`, `price.output.total`, and `request.requestId`;
- literals: strings, numbers, booleans, and `null`;
- operators: `==`, `!=`, `>`, `>=`, `<`, `<=`, `&&`, `||`, and `!`;
- parentheses for grouping.

Functions and scripts are not supported in conditions.

## Waits, Tasks, And End Statuses

Use time waits for delayed continuation:

```orq
wait approval_timer 24h -> approval
```

Use named receiver waits when the workflow pauses for an external callback:

```orq
wait approval ApproveOrderReceiverV2 timeout 24h -> done
```

Use top-level `task` declarations plus flow `task` blocks for work completed through OrqFlow web UI or generated task completion endpoints:

```orq
task ReviewOrder {
  input CreateOrder
  timeout = 24h
}

flow CreateOrderFlow {
  task review ReviewOrder -> complete_route
}
```

Use `end` for terminal request statuses:

```orq
end ok done
end failure invalid_order
end cancel approval_expired
```

`end ok` marks the request successful, `end failure` marks it failed, and `end cancel` marks it cancelled. `end failure ... rollback` and `end cancel ... rollback` run the configured service cube `undo` compensation in reverse order before the request is finalized.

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
- `apps/backend/internal/workflow` converts the contract into runtime graph metadata and validates runtime graph behavior: start/end shape, reachable blocks, executable block semantics, graph cycles, payload schemas, context mutation, timers, routing blocks, and runtime validation issues.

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
- Delete or rename a cube, receiver, topic, flow, or flow block that may be used by published snapshots.
- Delete or change a field tag, field type, repeated marker, or enum number.
- Rename or remove a backend used by published snapshots.
