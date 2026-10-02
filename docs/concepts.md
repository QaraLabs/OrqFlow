# OrqFlow concepts

OrqFlow separates the workflow definition, its deployed version and each
running request. This lets operators inspect an execution using the definition
that actually started it, even after a newer definition is deployed.

## Workflow definitions and snapshots

A workflow is either an authored `.orq` contract, a public `.orq.json` graph,
or an imported BPMN process. Each definition has one exact, case-sensitive
`workflowId`. Deployment validates it and stores an immutable snapshot. A
workflow has one active snapshot for new requests; deploying a changed
definition updates that active pointer. A request retains its original
snapshot until it ends or an operator explicitly migrates it.

Snapshot identity covers the complete immutable definition, including display
labels and diagram coordinates. A separate semantic hash ignores presentation
changes and identifies changes to execution behavior, such as a route,
condition or worker topic. This lets the console distinguish a diagram edit
from a behavioral change while preserving the exact deployed document.

## Requests, executions and events

A request is the durable instance created from the entry receiver. It contains
the business key, workflow and snapshot identities, current variables, revision
and status. A workflow can have multiple concurrent executions: parallel
branches and subprocesses each have their own execution identity and position
in the graph. Events record accepted runtime transitions and operator actions.

The runtime persists state and transitions in Postgres. External messages,
worker results, variable updates and timer expiry are inputs to the execution;
the runtime records their accepted order. OrqFlow is not a byte-for-byte replay
engine, and business side effects performed by workers must be made idempotent
by the application.

## Waits, jobs and manual tasks

`wait` steps pause until a correlated message or timer. A message may be
correlated by request ID or business key and topic; correlation must identify a
single active waiter. The durable inbox publish API is useful when the message
may arrive before its workflow wait is active; see the [HTTP API guide](guide.md#messages-variables-and-manual-tasks)
for request fields and receipt behavior.

`call` steps create durable jobs for external workers. Workers pull jobs under
expiring leases. Delivery is at least once; a worker must use the job ID or
idempotency key when calling systems with side effects. The lease token fences
completion, failure, extension and release so that a stale worker cannot finish
a job after another worker has acquired it.

`task` steps create durable manual work. A task is completed by an operator or
an application using the task API. This is distinct from a worker job: tasks
represent human decisions and have assignment and revision information.

## Incidents and recovery

An unhandled runtime error or exhausted technical retry can leave a request in
an incident state with its affected execution and block recorded. Operators
inspect the request context and event history before restarting or cancelling
work. Restarting retries the incident execution; it does not undo an external
side effect already performed by a worker.

See [execution architecture](architecture.md) for persistence and concurrency
details, and [operations](operations.md) for deployment and runtime setup.
