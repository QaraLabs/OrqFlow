# Operator guide

The operator console is the working view of deployed workflows and their
requests. It is designed to help answer three questions: which workflow
version is active, what is happening in this request, and what action is safe
to take next.

## Find and start work

At `/`, select a workflow to see its graph and request lists. Search requests
by their identifiers, status, current activity or business key. The graph shows
the source layout for imported processes; selecting a node opens its source ID,
kind and relevant routing or mapping details. The workflow summary identifies
the graph size and source/version information.

Use **Start request** to submit an object-shaped JSON input. An optional
business key is sent with the request and can be used later for correlation.
The API explorer at `/swagger` remains available for inspecting the generated
workflow API and testing receiver operations.

Use [`/modeler`](modeler.md) to create a draft or edit an imported workflow
graph. Modeler changes are validated and deployed as a new active snapshot;
they do not modify versions already pinned by running requests.

## Inspect an execution

Open a request to see its pinned snapshot, status, revision, active executions,
variables and event history. A request may have several active positions when
parallel branches or subprocesses are running. Event history is paginated; use
it to understand the order of accepted messages, job completions and operator
actions.

Variable values may contain sensitive business data. Inspect only the values
needed to diagnose the run, and protect access to the operator endpoints with
`ORQFLOW_CONTROL_TOKEN` outside local development.

## Work the inbox and jobs

The task workspace lists durable human tasks, including task ID, workflow,
request, topic, assignment and due information. Claim a task before acting when
your team uses assignment; complete it with the task output expected by the
workflow. Actions include the task revision so a stale screen cannot overwrite
a newer update.

For imported user tasks, assignee, candidate users/groups, form key, due date
and follow-up date are evaluated when the task activates and retained with that
activation. Clearing the assignee returns the task to unassigned work. Candidate
metadata and form keys are exposed for application integrations; OrqFlow does
not render an external form or enforce per-user identity permissions from those
fields. The control token protects the operator API as a whole.

`/jobs` is for external worker jobs, not human tasks. It shows job availability,
lease and retry state. A job can be delivered again after a lease expires, so
worker side effects must be idempotent.

## Diagnose incidents and change versions

Read the request state, active execution and recent events before restarting or
cancelling an incident. Restarting retries the failed execution and does not
reverse completed external effects. Cancelling terminates runtime work and
invalidates its active jobs; it does not roll back changes made in other
systems.

For a service incident, restart resets the failed durable job and its retry
budget together with the execution. The stable job ID remains suitable for
downstream idempotency, but a new worker lease is required: completions from the
old lease are rejected. If another operator or worker has changed the request,
refresh the details before retrying a stale action.

Use version comparison to understand what changed between snapshots. For live
nonterminal requests, use migration preview first and apply only if the preview
passes for the same request revision, target snapshot and node mapping. See
[workflow version lifecycle](version-lifecycle.md) for the compatibility model.

## Access and API explorer

Set `ORQFLOW_CONTROL_TOKEN` to require a bearer token for operator API routes.
The web console stores the operator token in browser-local storage when entered.
Use the Swagger view to inspect and call the active workflow's OpenAPI
operations; it does not replace the operator's request and execution views.
