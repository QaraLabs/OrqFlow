# Explicit Go types for native graph bindings

Native graph generation defaults to `map[string]any` because a graph does not define Go DTOs. Supply a bindings JSON file when the application already owns those types:

```sh
orqc generate workflow.orq.json gen --package workflow --bindings bindings.json
```

The file declares exact Go import aliases and maps only known graph topics. Every declared type must be an exported type selector through a declared alias; the generator never derives DTO names from titles, topics, or block IDs.

```json
{
  "imports": [
    { "path": "example.com/orders/contracts", "alias": "contracts" }
  ],
  "start": "contracts.StartOrderInput",
  "services": {
    "reserve-stock": {
      "input": "contracts.ReserveStockInput",
      "output": "contracts.ReserveStockOutput"
    }
  },
  "messages": {
    "dispatch-approved": "contracts.DispatchApproval"
  }
}
```

`start` is optional. Service entries require both `input` and `output`; message entries declare the payload type. Mappings may be partial, so unbound services and messages keep their `map[string]any` signatures. Unknown topics, malformed types, undeclared or duplicate import aliases, duplicate paths, generated-name collisions, and unknown JSON fields are errors. Imports must all be used by a binding.

For each receive topic, generated clients keep the existing `Send<Topic>` call and add `Publish<Topic>` for durable inbox delivery. The publish helper takes a stable message ID plus request ID or business key and returns `orqclient.MessageReceipt`.

`examples/typed-migration` shows the complete path: explicit DTO definitions, bindings JSON, committed generated bindings, typed handlers, a worker executable, and a consumer test that runs a real `orqclient.Worker` against `orqtest`'s HTTP fixture. The fixture tests the SDK HTTP contract and lease behavior; it does not claim to prove OrqFlow engine durability.
