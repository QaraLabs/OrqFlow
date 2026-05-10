# Examples

## Orders Mini

Path: `examples/orders-mini`

- `workflow.orq`: feature showcase workflow contract.
- `gen/ordersv1`: generated Go integration package created by `task generate`.
- `backend.go`: tiny receiver backend using generated server helpers.
- `README.md`: example-specific instructions.

Run everything:

```bash
task example APPROVE=y
```

Run only the receiver backend:

```bash
go run ./examples/orders-mini
```

## Current Showcase

`examples/orders-mini/workflow.orq` intentionally demonstrates every workflow feature currently implemented in the runtime/modeler:

- service cube execution (`ValidateOrder`, `PriceOrder`).
- receive waits (`CreateOrderReceiver`, `ApproveOrderReceiver`).
- explicit graph edges with `->`.
- edge annotations with `note`.
- block colors.
- design-only no-op `task` blocks.
- exclusive gateway routes with ordered `when` conditions and one `default` route.
- explicit loop gateway routes with repeat and exit paths.
- `if` shorthand gateway with an explicit `default` route.
- `kill` token terminal.
- `finish` request terminal.
- persisted modeler coordinates in `layout CreateOrderFlow`.

The example does not claim support for planned-but-unimplemented blocks such as boundary events, parallel joins, inclusive joins, or subprocesses.
