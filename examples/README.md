# Examples

Run the smallest example:

```sh
task example
```

Choose another workflow with `EXAMPLE=approval` or `EXAMPLE=worker`.

- `quickstart` mutates context and completes without a worker.
- `approval` waits for a correlated decision and can be interrupted by a timer
  or variable update.
- `worker` creates a leased external job with retries for worker-pod testing.

The operator UI is served at <http://127.0.0.1:17400>. Stop it with Ctrl+C.
