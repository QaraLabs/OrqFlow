# Workflow version lifecycle

Deployments create immutable workflow snapshots. A request starts against the
active snapshot and remains pinned to it as the workflow advances. This keeps
new deployments from silently changing the meaning of work already in
progress.

## Deploy and compare

Validate a definition before deploying it:

```sh
task build
./bin/orqflow validate path/to/workflow.orq.json
./bin/orqflow deploy path/to/workflow.orq.json --local
```

For shared environments, omit `--local`: the normal deployment path requires a
clean, committed source file and records Git provenance. Deployment validates
all supplied workflows before sending any of them. Redeploying the same
definition reuses its snapshot. A changed definition, including a presentation
edit, activates a different immutable snapshot for future requests. The
separate semantic hash stays unchanged when only labels or geometry change.

The operator console's version view lists stored snapshots and compares two
versions. A comparison separates executable changes from presentation changes.
Use the diff to review the proposed target before considering live work.

## Migrate a running request

Migration is an explicit, optimistic operation on one nonterminal request. The
operator selects a target snapshot, maps source node IDs to target node IDs
where identities changed, and previews compatibility. Matching node IDs can
remain unmapped. The preview checks the request's current revision and reports
issues; changing the request after preview makes that preview stale. Apply only
the preview for the same target, mapping and request revision.

The migration preserves the concrete execution state rather than replaying the
process from its entry. In-flight execution positions, active subprocess scopes
and variable state must have a valid counterpart in the target graph. If the
preview reports incompatibility, revise the mapping or leave the request on its
current snapshot. A terminal request cannot be migrated.

Migration is conservative around durable coordination. An active service call
keeps its block identity until its job drains. While multiple tokens are live
or join arrivals are saved, executable flow routes and arrival IDs throughout
the workflow must remain stable after applying the block mapping; coordinator
IDs also stay unchanged because saved arrivals reference those IDs. This protects
future BPMN joins as well as joins already waiting. Diagram labels may change
without changing route compatibility. Apply rechecks compatibility and the
expected request revision immediately before its compare-and-swap update.

The design follows the practical migration model of immutable definitions plus
a concrete execution marking and explicit activity mapping, as described in
[Camunda's process-instance migration guide](https://docs.camunda.org/manual/7.24/user-guide/process-engine/process-instance-migration/).
The [workflow-net soundness literature](https://www.vdaalst.com/publications/p526.pdf)
provides useful theory for reasoning about markings and completion, but OrqFlow's
preview is a compatibility check for its persisted execution model. It is not
a general proof of behavioral equivalence for arbitrary Petri nets or every
possible future input.

For BPMN conversion limits, see the [Camunda migration guide](bpmn.md). For the
graph-level comparison format, see [Graph diff](graph-diff.md).
