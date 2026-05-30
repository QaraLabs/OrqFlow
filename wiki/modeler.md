# Modeler

The modeler is a local workflow layout editor. It is separate from `orqflow serve` so the runtime API remains deploy-driven and read-only with respect to workflow source files.

## Start

```bash
orqflow modeler examples/orders-mini/workflow.orq
```

Inside the direnv-enabled project shell, `orqflow` resolves to the repo-local wrapper and runs `task build` first when `bin/orqflow` is missing. The command then runs:

```bash
orqflow modeler --workflow examples/orders-mini/workflow.orq
```

Flags:

- `--workflow <path>`: workflow `.orq` file to edit.
- `--addr <addr>`: listen address. Default: `:17402`.
- `--no-open`: do not open a browser.

Workflow resolution:

- explicit `--workflow` is converted to an absolute path and validated as a file;
- the project root is the containing git root when available, otherwise the workflow file directory;
- without `--workflow`, the command uses the only tracked `.orq` file in the current git repository;
- zero or multiple tracked `.orq` files require an explicit `--workflow`.

## Local API

The modeler exposes local-only endpoints under `/api/v1/modeler/*`:

- `GET /api/v1/modeler/workflow`: current source hash, path, validity, validation issues, and generated runtime definition.
- `PUT /api/v1/modeler/layout`: save layout coordinates into the `.orq` file.
- `GET /api/v1/modeler/events`: current state payload for polling/SSE-style clients.

These endpoints are not served by `orqflow serve`.

## Layout Save Behavior

Layout is stored in a top-level `layout <FlowName>` block:

```orq
layout CreateOrderFlow {
  block start at 0,0
  block validate-v2 at 520,0
}
```

Save requests include `flow`, `sourceHash`, and `blocks`. The server:

- rejects an empty flow or empty block list;
- checks `sourceHash` against the current file hash and returns `409 Conflict` when the file changed on disk;
- rewrites only matching `block <id> at <x>,<y>` coordinates inside the target layout block;
- appends a layout block when one does not exist;
- validates the modified source before writing;
- writes atomically through a temporary file and rename.

Invalid modified workflow source returns `422 Unprocessable Entity`.

## Canvas Behavior

- Default layout flows left to right and may grow the canvas to avoid collisions.
- Edges are BPMN-like orthogonal paths with arrowheads and perpendicular stubs at node ports.
- Edge annotations are callouts near the line. Hovering/clicking highlights the line and connected blocks.
- Conditional lines expose route conditions. Default routes use a slash marker instead of visible `default` text.
- `start`, `end`, and timer `wait` blocks render as compact event circles.
- `choose`, `fork`, `join`, `race`, and `repeat` routing blocks render as compact diamonds.
- `call`, receiver `wait`, and `task` blocks render as task cards.
- Timer nodes show configured duration. Runtime tokens can show wake-up time for timers and retries.

## Operator Relation

The modeler edits source layout. The operator console reads deployed workflow/runtime state from `/api/v1/operator/runtime` and request endpoints. Editing a layout file does not affect a running runtime until the workflow is deployed again.

See [Runtime and Storage](./runtime-storage.md) for deployment and snapshot rules.
