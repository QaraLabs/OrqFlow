# Workflow modeler

Open `/modeler` from the operator console to create and edit an explicit
workflow graph. The modeler is a draft editor; it does not change a running
request or edit a deployed snapshot in place.

## Start a draft

Choose **New workflow** to start with a start event connected to an end event.
Use **Open workflow** to load a native `.orq.json` graph or a BPMN XML file.
Successful imports retain source element IDs, diagram positions, containment,
mappings, and graph properties. If BPMN contains executable behavior the
importer cannot represent, the modeler shows the issue list and import report
and keeps the current draft unchanged. It will not offer a partial conversion
for deployment. Fix the source and import it again.

Drafts are saved in this browser's local storage. **Export JSON** downloads the
current complete graph as `<workflow>.orq.json`; use that file as the source of
truth for review and version control. Loading a deployed version copies its
definition into the draft editor. It does not alter that snapshot.

## Edit the graph

Add a start or end event, service task, user task, receive task, timer, gateway,
or subprocess from the palette. Click a palette item to add it, or drag it onto
the graph. Drag graph nodes to arrange them, then connect node handles to add a
sequence flow. Select a node or flow to edit it in the properties panel. Use
**Undo** and **Redo** to move through edits; deleting a subprocess also removes
its contained child graph.

The properties panel edits the common fields directly: names, worker or user
task topics, timer durations, sequence-flow conditions and default routes.
Imported source IDs remain stable. **Advanced JSON** exposes the full graph,
including scopes, boundary configuration, retry and error policies, mappings,
and source-specific fields. The editor retains properties it does not have a
dedicated control for. If a field has execution meaning, validate the edited
graph before deployment.

The modeler authors the graph contract consumed by OrqFlow, not arbitrary
Camunda BPMN. BPMN import supports the bounded executable subset described in
the [Camunda migration guide](bpmn.md); unsupported executable constructs are
reported and block that import.

## Validate and deploy

Choose **Validate** to send the complete current graph to the backend validator.
Issues include a graph path and a message. Any edit invalidates the previous
validation result, so you must validate the exact draft you intend to deploy.
The **Deploy** action stays disabled until the latest validation succeeds with
no issues. Deployment uses the normal deployment API and activates a new
immutable workflow snapshot. New requests use the active snapshot; existing
requests remain pinned to their original version. See [workflow version
lifecycle](version-lifecycle.md) before changing a workflow used in production.

The canvas is for editing workflow definitions. To inspect how a request is
executing, return to the [operator console](operator-guide.md) and open that
request's graph and execution details.
