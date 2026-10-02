# Execution architecture

OrqFlow uses an explicit graph as the executable contract. Camunda BPMN imports
produce a versioned `.orq.json` graph; the existing `.orq` language remains useful
for authoring typed Go contracts. Both run on the same Postgres runtime and jobs API.

```mermaid
flowchart LR
  BPMN[Camunda BPMN] --> Import[orqbpmn]
  Import --> Graph[orqgraph: explicit graph]
  Modeler[Browser modeler] --> Graph
  Graph --> Validate[Validate and hash]
  Graph --> Generate[orqgen: Go bindings]
  DSL[Typed .orq] --> Compiler[orqcontract compiler]
  Compiler --> Runtime[Runtime]
  Validate --> Runtime
  Runtime --> Postgres[(Postgres)]
  Runtime --> Console[Operator console]
  Postgres --> Jobs[Leased external jobs]
  Generate --> Worker[Go worker]
  Worker <--> Jobs
```

## Package responsibilities

| Package | Responsibility |
| --- | --- |
| `packages/go/orqgraph` | Public graph types, strict JSON parsing, graph validation, canonical serialization and semantic hash |
| `packages/go/orqbpmn` | BPMN XML import, element accounting, supported-extension checks and diagnostics |
| `packages/go/orqexpr` | Pure expressions; no host code, filesystem, network or clock access |
| `packages/go/orqcontract` | Typed `.orq` parser, imports, formatting and compatibility checks |
| `packages/go/orqgen` | Go types, handler interfaces, worker registration and workflow clients |
| `packages/go/orqclient` | Configurable HTTP client, leased workers, cancellation, renewal and typed API errors |
| `packages/go/orqtest` | HTTP worker fixture for consumer tests of the SDK lease contract |
| `apps/backend/internal/workflow` | Source loading, deployment provenance and runtime state models |
| `apps/backend/internal/runtime` | Token advancement, waits, joins, subprocesses, incidents and operator actions |
| `apps/backend/internal/database` | Atomic state updates, execution queue and fenced job leases |
| `apps/web/src/routes/-components` | Operator graph, request history, job inspection and actions |

## What determinism means

A graph contains explicit node and edge IDs. The importer retains original BPMN
IDs and sequence-flow order. Exclusive decisions use the first matching outgoing
flow in that order, then the declared default. Parallel and inclusive decisions
have distinct join and split behavior. There is no hidden dependency on Go map
iteration or declaration order for choosing a route.

Canonical graph JSON sorts node declarations and scope membership while retaining
outgoing-flow priority. The semantic SHA-256 hash excludes layout and display
text. Moving a diagram node preserves the semantic hash, while changing a
condition, topic or flow order changes it. Snapshot identity covers the full
canonical definition, so diagram edits are also retained as immutable versions.
JSON rejects unknown fields,
duplicate keys and extra trailing documents. Validation checks references,
containment, reachability, expressions and boundary attachments before deployment.

Each request is pinned to an immutable snapshot. A deployment changes the active
pointer for future requests. Existing requests retain their graph, including after
a server restart. A missing snapshot is an error; the runtime never substitutes
the current workflow.

External inputs are still inputs: message arrival, successful job completion,
variable updates and elapsed timers affect the route. Their accepted order is
recorded in persisted request revisions and activity events. Two runs with different
payment responses or callback order are not promised to finish identically.
Execution IDs and timestamps identify actual runs; this is not a byte-for-byte
replay engine. Business side effects belong to workers and require idempotency.

Version migration operates on this persisted execution state. It validates the
concrete active positions and scopes against a target snapshot, using explicit
node ID mappings where identities changed. This preserves the request's
execution marking and variables when the mapping is compatible; it does not
prove general behavioral equivalence for every future input.

## Durability and concurrency

The runtime stores tokens, variables and request revisions in Postgres. A
subprocess activation has its own identity; its child tokens and boundary watchers
belong to that activation. A normal end consumes its token, and a subprocess
continues when its child work is complete. Termination and interrupting boundaries
cancel the affected work. Normal end events do not terminate unrelated branches.

Workers claim jobs with expiring leases and fencing tokens. Completion, failure,
extension and release require the current lease token. Completed jobs wake their
execution. Cancelling an execution also invalidates its available or leased jobs.
Retrying a job preserves its idempotency key; revisiting a service node in a loop
creates a new activation.

Delivery is at least once. For example, a worker can commit a payment and lose its
network connection before acknowledging the job. Use the job's `IdempotencyKey`
in the downstream operation. Generated handlers can obtain the complete job from
`orqclient.JobFromContext(ctx)`.

Business error codes and technical failure messages are stored separately. BPMN
error handlers match business errors; ordinary failures use retry/incident handling.
A wildcard BPMN error handler must not hide an infrastructure failure.

Multiple engine processes coordinate through the shared database and optimistic
request revisions. Do not rely on an in-process mutex as a distributed lock.

## Authoring choice

Use BPMN import when migrating an existing Camunda model. Review the resulting
JSON and import report, then generate workers from that graph. The imported graph
retains source coordinates for the operator view and supports nested subprocesses.

Use `.orq` for new typed worker contracts when its syntax fits the process. Its
existing flat `scope` construct is separate from BPMN embedded subprocesses. A
BPMN diagram generally does not define complete JSON payload types, so generated
BPMN handlers accept variable maps; the generator does not invent a domain schema.

No Java delegates, JavaScript runtime, arbitrary EL bean invocation, message broker
or embedded business-service server is required. Unsupported executable BPMN
constructs produce diagnostics and prevent a successful import.
