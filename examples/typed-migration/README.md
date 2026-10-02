# Typed native graph worker

This example binds the imported order graph to application-owned Go DTOs. Its bindings file maps the workflow entry, service topics, and receive topic to exact exported types in `contracts/types.go`; no type names are inferred by the generator.

Regenerate the committed client and worker interfaces from the repository root:

```sh
nix develop -c orqc generate examples/migration/order.orq.json examples/typed-migration/gen --package typedmigration --bindings examples/typed-migration/bindings.json
```

Run the consumer contract test with `go test ./examples/typed-migration/...`. It executes the actual SDK worker against the in-memory HTTP fixture and checks typed input decoding and completion. The fixture models HTTP lease fencing and redelivery and does not verify database or engine durability.

Run the worker against a deployed `OrderFulfillment` graph with `go run ./examples/typed-migration`. Set `ORQFLOW_URL` and optionally `ORQFLOW_WORKER_TOKEN` to configure the API connection. It implements the same validation, stock, payment, dispatch, and cancellation service topics as the untyped migration example.
