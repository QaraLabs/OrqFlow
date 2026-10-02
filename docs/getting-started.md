# Getting started

This walkthrough starts the bundled runtime and UI, then creates a request in a
deployed workflow. It uses the repository's local examples and Postgres setup.

On Linux or macOS, use a Nix installation with flakes enabled and Docker Compose
v2. On Windows, run these commands in WSL2 with Nix installed in the distro and
Docker Desktop's WSL integration enabled; native Windows is not supported by
this setup. The [Russian runbook](quickstart-ru.md) also walks through business
errors, BPMN modeling, migrations, and browser acceptance.

## Start the examples

Install the tools through the Nix shell, generate committed example artifacts,
and run the integrated example:

```sh
nix develop
if [ ! -f .env ]; then cp .env.example .env; fi
task setup
task generate
task example
```

`task example` builds the runtime and workers, starts the runtime, deploys the
quickstart, approval, worker, and imported order workflows, then starts Vite.
Open [the workflow console](http://127.0.0.1:5173/), [jobs](http://127.0.0.1:5173/jobs),
the [modeler](http://127.0.0.1:5173/modeler), or
[the API explorer](http://127.0.0.1:5173/swagger). The API listens on
`http://127.0.0.1:17400`. Stop the example with Ctrl+C.

The default local database URL uses Docker Compose when Postgres is not already
available. To use another Postgres instance, set `ORQFLOW_DATABASE_URL` in
`.env`; the runtime then uses that database instead of starting Compose.

## Start a workflow request

Choose an active workflow in the console and use **Start request**. The API
accepts the workflow's input as a JSON object. For example, the quickstart
workflow can be started with:

```sh
curl -X POST http://127.0.0.1:17400/api/v1/workflows/GreetingFlow/requests \
  -H 'Content-Type: application/json' \
  -H 'X-OrqFlow-Business-Key: greeting-42' \
  -d '{"name":"Ada"}'
```

The `workflowId` is the exact, case-sensitive flow name or imported BPMN process
ID. The business-key header is optional. When supplied, it identifies the
request to external systems and cannot be changed later.

Open the request in the console to inspect its pinned workflow version, current
state, variables, executions and recorded events. Requests waiting on external
work appear in the Jobs view; the bundled worker handles the example topics.

## Import a BPMN process

Use the importer to create an explicit graph and a report of mapped source
elements. Validate and review both outputs before deployment:

```sh
task build
./bin/orqc import-bpmn process.bpmn process.orq.json --report import.json
./bin/orqc check process.orq.json
./bin/orqc generate process.orq.json gen --package process
./bin/orqflow deploy process.orq.json --local
```

The report accounts for the executable elements accepted by the importer.
Unsupported behavior is reported instead of being treated as executable.
Read the [Camunda migration guide](bpmn.md) for the supported subset and its
limits. The import report is not a substitute for validating business behavior
and worker implementations in the target environment.

## Next steps

- [Concepts](concepts.md) explains workflows, snapshots, requests, jobs and
  durable waits.
- [Operator guide](operator-guide.md) covers inspecting and acting on live work.
- [Modeler](modeler.md) covers visual editing, import/export, validation and deployment.
- [Workflow version lifecycle](version-lifecycle.md) describes immutable
  deployment versions and explicit migration.
- [Operations](operations.md) covers runtime roles, Postgres and access tokens.
- [Testing](testing.md) shows focused and repository-wide verification.
- [Complete language and API guide](guide.md) documents `.orq`, workers and
  HTTP endpoints.
