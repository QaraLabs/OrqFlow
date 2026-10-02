# Go SDK

Import `github.com/QaraLabs/OrqFlow/packages/go/orqclient` from your Go
application. Use generated bindings when the workflow owns the topic names and
payload contract; use `Handle` directly for a small integration or a shared
worker that subscribes to several workflows.

## Run a worker

The following function runs until its caller cancels `ctx`. Supply the runtime
URL and worker credential from application configuration:

```go
func runWorker(ctx context.Context, baseURL, token string) error {
    worker := orqclient.New(orqclient.Config{
        BaseURL: baseURL,
        WorkerID: "inventory-1",
        Token: token,
        Concurrency: 8,
        LeaseDuration: 30 * time.Second,
        RequestTimeout: 20 * time.Second,
    })
    worker.Handle("check-stock", func(ctx context.Context, job orqclient.Job) (map[string]any, error) {
        if err := ctx.Err(); err != nil {
            return nil, err
        }
        // Pass job.IdempotencyKey to a downstream system when writing data.
        return map[string]any{"stockAvailable": true}, nil
    })
    return worker.Run(ctx)
}
```

In an executable, derive `ctx` with `signal.NotifyContext` and cancel it on
shutdown. Use a distinct worker ID for each process. `Concurrency` bounds the
number of in-flight handlers in that worker; other processes can subscribe to
the same topic. The server fences each individual lease.

`packages/go/orqclient` provides workflow request methods and a pull worker. Configure `BaseURL`, `WorkerID`, and an optional bearer `Token`; register handlers with `Handle`, then run the worker until its context is canceled. The worker renews its lease while a handler runs. Cancellation asks handlers to stop and releases their current leases through a short, independent acknowledgement context. Handlers should honor their context and use `JobFromContext` or the `Job` argument for idempotency metadata.

## Start requests and publish callbacks

```go
api := orqclient.NewClient(orqclient.Config{
    BaseURL: baseURL,
    Token: operatorToken,
    HTTPClient: &http.Client{Timeout: 15 * time.Second},
})
request, err := api.StartRequest(ctx, "OrderFulfillment", "order-42", map[string]any{
    "orderId": "order-42", "amount": 125,
})
if err != nil {
    return err
}
receipt, err := api.PublishMessage(ctx, "dispatch-approved", orqclient.PublishMessageOptions{
    WorkflowID: "OrderFulfillment",
    MessageID: "approval-order-42",
    RequestID: request.RequestID,
    TTL: 24 * time.Hour,
}, map[string]any{"approved": true})
```

`Client.PublishMessage` publishes to the durable message inbox. Provide a workflow ID, stable message ID, and exactly one request ID or business key; its receipt reports whether the message is pending or already consumed. Non-positive TTL uses the server default, and a positive duration is rounded up to seconds. Existing `SendMessage` remains the direct correlation API.

Reuse the same message ID and payload when retrying a callback. Reusing the ID
with different content or correlation returns a conflict. A pending receipt
means the inbox stored the callback; it does not mean the workflow has reached
or completed its receive activity. Inspect the request to observe its progress.

## Failures and observability

Return `orqclient.BusinessError` for a business rejection that should fail the job with a stable `errorCode`. Both value and pointer errors are supported through wrapping. Other errors fail the job without an error code. A successful handler response completes the job. Completion, failure, and release are fenced by the lease token; API errors are returned to `Run`.

`Config.Observer` can receive lifecycle events for metrics and logs. Events include worker/topic/job idempotency identifiers, attempt, elapsed duration, and API error code/status where available. They deliberately omit input, output, lease tokens, credentials, and raw handler errors. Keep observer callbacks fast and concurrency-safe: callbacks can run concurrently across workers.

## Generate and test bindings

```sh
./bin/orqc generate workflow.orq.json gen --package orders
# For existing application DTOs:
./bin/orqc generate workflow.orq.json gen --package orders --bindings bindings.json
```

Implement the generated handler interfaces or handler functions and register
the resulting `WorkerHandlers` with the worker. See [typed bindings](typed-bindings.md)
and the [runnable typed example](../examples/typed-migration) for exact DTOs,
registration and consumer tests.

`packages/go/orqtest` provides an in-memory HTTP jobs fixture for consumer tests. Enqueue jobs, pass its URL to a real `orqclient.Worker`, and inspect resulting states with `Get`. The fixture exercises the SDK's HTTP contract, cancellation release, redelivery, and stale-token fencing. It does not run OrqFlow's database, scheduler, or runtime engine and makes no engine durability guarantee.
