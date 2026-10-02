---
name: react-flow
description: Use @xyflow/react for OrqFlow's runtime workflow graph and any explicitly requested node-editor behavior.
---

# React Flow in OrqFlow

The shared graph implementation is `apps/web/src/routes/-components/flow-canvas.tsx`.
Reuse its graph types and layout helpers in the visual modeler under
`apps/web/src/routes/-components/modeler/`. Keep graph derivation pure and test
it without a browser where possible. The modeler edits complete native graph
documents; preserve unedited fields, outgoing edge order, scopes and mappings.

## Project rules

- Keep runtime visualization read-only: no drag, connect, or mutation handlers
  unless the task explicitly restores an editor.
- Keep the canvas inside a container with a real height and load
  `@xyflow/react/dist/style.css` once through the existing app styles.
- Define custom node/edge types outside render so React Flow does not recreate
  them on every render. Keep node data serializable and keyed by stable block
  IDs.
- Use the existing flow layout and edge routing code; do not add an automatic
  layout dependency for a local positioning change.
- If viewport APIs are used, call them from a descendant of
  `ReactFlowProvider` and verify the canvas is mounted before fitting the view.
- Preserve accessibility and readable edge labels at the actual operator
  canvas size; add a focused test for non-trivial graph transformations.

Do not add a second graph library or a modeler-specific abstraction for a
runtime-only visualization.
