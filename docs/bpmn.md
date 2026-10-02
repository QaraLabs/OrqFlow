# Migrating a Camunda process

```sh
nix develop
# Convert, validate and record which source elements were mapped.
go run ./cmd/orqc import-bpmn process.bpmn workflow.orq.json --report import.json
# Validate the saved executable graph independently of the XML importer.
go run ./cmd/orqc check workflow.orq.json
# Generate a Go worker package and workflow client.
go run ./cmd/orqc generate workflow.orq.json gen --package process
# Deploy the reviewed graph. Direct .bpmn deployment is also supported.
go run ./cmd/orqflow deploy workflow.orq.json --local
```

Without `--local`, deployment uses a clean committed source file from Git.
`orqc import-bpmn` writes no executable graph when conversion or graph validation
fails. Its optional report is JSON and identifies source element IDs and reasons
for unsupported behavior. Input, output and report must be different files.

## Reference processes and conversion coverage

[`examples/bpmn`](../examples/bpmn) contains two large synthetic Camunda 7 processes built as importer
stress tests. They combine nested containment, every gateway kind, repeated
topics, conditions, event references and mappings. The corresponding `.orq.json` and
`.import.json` files are generated and committed. `task generate` reproduces them.

A successful report accounts for every executable node and sequence flow. This
is a measurable claim about those input diagrams, not a claim that all of BPMN 2.0,
all Camunda extensions or arbitrary Java code can be migrated automatically.
Business handler implementations are application code and are supplied separately.
The runtime tests exercise supported control-flow semantics and real PostgreSQL
persistence. A differential harness also runs the two synthetic fixtures through
Camunda 7.24 and OrqFlow against the same external inputs, comparing observable
quiescent wait markings and completion. The current comparison is a bounded set
of traces, not exhaustive path coverage or a certification of arbitrary BPMN.
The harness is `TestCamundaReferenceQuiescentTraces` in
`apps/backend/internal/app/camunda_differential_test.go`.

For a reproducible local comparison, provide a disposable PostgreSQL database
and use the checked-in harness. It downloads the pinned official Camunda 7.24
archive, verifies its checksum, and starts a reference engine with its job
executor disabled. The port `18080` must be free:

```sh
ORQFLOW_TEST_DATABASE_URL='postgres://user:password@127.0.0.1:5432/orqflow_test?sslmode=disable' \
  nix develop -c bash tools/verification/camunda.sh
```

For prerequisites, the exact command for an already-running reference engine,
and the browser acceptance suite, see [Testing workflows](testing.md).

The tests deploy `process_a.bpmn` and `process_b.bpmn` from the synthetic
reference set themselves. They control external task completions, messages and
timer deadlines, then compare the engines at quiescence. This evidence supports
only the tested traces; it does not establish equivalence for untested inputs,
Camunda extensions or executable code outside the importer subset.

## Supported executable model

- External service tasks retain their exact Camunda topic. Duplicate topics share
  one generated handler while each task activation remains a separate job.
- None start/end events, manual tasks, receive tasks and message references.
- Exclusive, parallel and inclusive gateways, including combined joins and splits.
- Embedded subprocesses with nested execution scopes.
- Interrupting boundary timers, conditions, business errors and escalations.
- Duration timers, including ISO day/time durations and variable references.
- Variable input/output mappings supported by the importer, with local activity
  inputs and explicit output propagation.
- Explicit sequence-flow conditions, default routes and loops in the graph.

The importer checks executable attributes and elements. Java delegates, scripts,
connectors and expression forms outside the pure expression language must be
replaced with external workers or supported graph behavior before import succeeds.
Diagram metadata and labels do not execute code. Source positions are kept for
inspection; presentation metadata does not affect the semantic graph hash.

Non-interrupting boundaries, intermediate error/escalation throws, standard BPMN
data associations and nested Camunda mapping lists/maps are rejected explicitly.
They are not required by the bundled reference diagrams.

Conditions use a pure, documented subset of Unified EL: scalar literals, variable
paths, comparisons, logical operators, `execution.getVariable` and
`execution.hasVariable`. BPMN evaluation includes scalar coercion, so a literal
mapping containing the string `true` can be compared to the boolean `true`.
The typed `.orq` expression API retains strict types. Arbitrary bean calls and
Java expressions are outside this subset.

OrqFlow makes progress durable at individual runtime transitions. Camunda's
internal transaction grouping is not reproduced. `asyncBefore`/`asyncAfter`
requirements are retained in the graph; they do not make OrqFlow execute Java
transactions or inline service code.

## Go integration

```go
api := orqclient.NewClient(orqclient.Config{
    BaseURL: "http://127.0.0.1:17400",
    Token: os.Getenv("ORQFLOW_TOKEN"),
    HTTPClient: &http.Client{Timeout: 15 * time.Second},
})
request, err := api.StartRequest(ctx, "OrderFulfillment", "order-42", map[string]any{
    "orderId": "order-42", "amount": 125,
})
```

Generated graph packages expose `WorkflowID`, `SemanticGraphHash`, handler
interfaces/functions, `WorkerHandlers.Register`, and a `WorkflowClient` with start,
message and inspection methods. The package name is selected with `--package`.
Names which would collide as Go identifiers are rejected rather than overwritten.

Use `orqclient.BusinessError{Code: "PAYMENT_DECLINED"}` for a modeled business
failure. Return an ordinary Go error for a technical failure. `errors.As` can
inspect `*orqclient.HTTPError` for status, API code and message.

The complete runnable integration is in
[`examples/migration`](../examples/migration/README.md). See
[architecture](architecture.md) for snapshot, token and determinism guarantees.

## Semantic references

Routing follows the source order and default-route behavior described in Camunda's
[exclusive gateway reference](https://docs.camunda.org/manual/7.24/reference/bpmn20/gateways/exclusive-gateway/).
Subprocess containment and completion follow the
[embedded subprocess model](https://docs.camunda.org/manual/7.24/reference/bpmn20/subprocesses/embedded-subprocess/).
Boundary conditions are based on the
[conditional event semantics](https://docs.camunda.org/manual/7.24/reference/bpmn20/events/conditional-events/).
Scalar coercion follows the supported rules in the
[Unified EL specification](https://jakarta.ee/specifications/expression-language/6.0/jakarta-expression-language-spec-6.0).
