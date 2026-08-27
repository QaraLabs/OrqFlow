# Examples

Run all bundled workflows in one runtime:

```sh
task example
```

- `quickstart` mutates context and completes without a worker.
- `approval` waits for a correlated decision and can be interrupted by a timer
  or variable update.
- `worker` creates a leased external job with retries for worker-pod testing.

The operator UI is served at <http://127.0.0.1:5173>. Stop it with Ctrl+C.
