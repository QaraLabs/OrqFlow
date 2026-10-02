// Package orqclient provides workflow request APIs and a durable pull worker.
//
// A handler can use its job idempotency key for downstream calls while retaining
// the typed input adapter:
//
//	worker.Handle("charge-card", orqclient.Adapt(func(ctx context.Context, input ChargeInput) (ChargeOutput, error) {
//		job, ok := orqclient.JobFromContext(ctx)
//		if !ok {
//			return ChargeOutput{}, errors.New("job metadata is unavailable")
//		}
//		return gateway.Charge(ctx, job.IdempotencyKey, input)
//	}))
package orqclient
