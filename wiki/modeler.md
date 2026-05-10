# Modeler

The modeler is a local workflow layout editor. It is separate from `serve` so the runtime UI remains read-only.

## Start

```bash
task modeler
```

Resolution order:

- `--workflow <path>` if provided.
- The only tracked `.orq` file in the current git repository.
- Error if the repository has zero or multiple `.orq` files and `--workflow` is omitted.

## Save Model

- Layout is stored in the `.orq` file as a top-level `layout <FlowName>` block.
- Save uses a source hash to detect concurrent file changes.
- The backend validates the modified source before writing.
- Writes are atomic and preserve non-layout file content.

## Canvas Rules

- Default layout flows left to right and may grow the canvas to avoid collisions.
- Edges are BPMN-like orthogonal paths with arrowheads and perpendicular stubs at node ports.
- Edge annotations are rendered as callouts near the line. Hovering or clicking an annotation highlights the same line and both connected blocks.
- Clicking a conditional line opens a small popover with the route condition. Default routes use a slash marker on the line instead of a `default` text label.
- Start, finish, kill, and timer nodes render as compact event circles.
- Exclusive, loop, parallel, and inclusive gateways render as compact diamonds.
- Service, receive, and task nodes render as rounded task cards.
- Timer nodes show their configured duration on the canvas. When a request is waiting on a timer or retry, token details include the wake-up time.
- Multiple incoming and outgoing lines are offset to avoid overlap.
- The default example is expected to render without node, line-label, or annotation overlap.

## Supported Metadata

The modeler reads runtime graph metadata from the workflow definition:

- `block.outgoing[]`: graph edges.
- `edge.condition`: route condition shown on click.
- `edge.default`: default-route slash marker.
- `edge.loopRole`: loop route role, either `repeat` or `exit`.
- `edge.annotation`: annotation callout shown on the canvas.
- `block.color`: visual palette value (`white`, `black`, `blue`, `green`, `amber`, `purple`).
- `block.layout`: persisted node coordinates from the `.orq` layout block.
