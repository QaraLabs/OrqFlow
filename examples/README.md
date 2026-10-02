# Examples

Run all bundled workflows in one runtime:

```sh
task example
```

- `quickstart` mutates context and completes without a worker.
- `approval` waits for a correlated decision and can be interrupted by a timer
  or variable update.
- `worker` runs a Go worker that processes longer than its 3-second lease,
  demonstrating automatic lease renewal and lifecycle logs.
- [`migration`](migration/README.md) imports a BPMN order process with parallel
  jobs, a nested subprocess, a message wait and interrupting boundaries. Its Go
  worker uses generated bindings.
- [`operations`](operations/README.md) provides two `OperationsReview`
  snapshots for manually trying human-task completion and safe live migration.
- `bpmn` contains two larger synthetic reference diagrams and their complete
  graph/import report outputs; their business handlers are application-specific.

The operator UI is served at <http://127.0.0.1:5173>. Stop it with Ctrl+C.
