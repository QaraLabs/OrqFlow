# Operator scenario graphs

`review-v1.orq.json` and `review-v2.orq.json` define the same
`OperationsReview` workflow. The v2 file changes only the end-event title, so
the pair demonstrates a presentation-only version comparison and migration
while a user task is waiting. Both files pass `orqc check`.

Start the bundled runtime with `task example`, then in a second terminal deploy
v1:

```sh
bin/orqflow deploy examples/operations/review-v1.orq.json --local
```

Start an `OperationsReview` request in the console and leave its human task
waiting. Then deploy v2:

```sh
bin/orqflow deploy examples/operations/review-v2.orq.json --local
```

Use the operator console to compare versions, preview and
apply the migration, publish a durable `confirmed` message while the human task
is still open, then assign and complete that task. The
[Russian runbook](../../docs/quickstart-ru.md#человеческая-задача-раннее-сообщение-и-миграция-в-консоли)
gives the full sequence and expected results.
