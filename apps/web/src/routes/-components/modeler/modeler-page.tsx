import type {
  Connection,
  Edge,
  Node,
  NodeChange,
  EdgeChange,
  NodeProps,
} from "@xyflow/react";
import type { ChangeEvent, DragEvent } from "react";

import { Link } from "@tanstack/react-router";
import {
  Background,
  Controls,
  Handle,
  MarkerType,
  MiniMap,
  Position,
  ReactFlow,
  ReactFlowProvider,
  useReactFlow,
  applyEdgeChanges,
  applyNodeChanges,
} from "@xyflow/react";
import {
  AlertCircle,
  ArrowDownToLine,
  ArrowLeft,
  ArrowUpFromLine,
  Check,
  FilePlus2,
  Redo2,
  Trash2,
  Undo2,
  Upload,
  Workflow,
} from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import type {
  WorkflowBlock,
  WorkflowSnapshot,
} from "@/routes/-components/types";

import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Field, FieldDescription, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { Textarea } from "@/components/ui/textarea";
import {
  useDeployModelerWorkflowMutation,
  useImportWorkflowMutation,
  useValidateWorkflowMutation,
} from "@/lib/api/modeler";
import { useSnapshot, useWorkflowVersions } from "@/lib/api/operations";
import { useWorkflowsQuery } from "@/lib/api/operator";
import { layoutBlocks } from "@/routes/-components/flow-layout";

import type {
  ModelerBlock,
  ModelerDefinition,
  ModelerEdge,
  ModelerPosition,
} from "./modeler-state";

import {
  addBlock,
  connectBlocks,
  createBlankDefinition,
  deleteBlock,
  deleteEdge,
  exportModelerDefinition,
  parseModelerDefinition,
  updateBlock,
  updateBlockPosition,
  updateEdge,
} from "./modeler-state";

const DRAFT_STORAGE_KEY = "orqflow.modeler.draft.v1";
const PALETTE = [
  { kind: "start", label: "Start", help: "Workflow entry point." },
  { kind: "end", label: "End", help: "Complete the current path." },
  {
    kind: "service",
    label: "Service task",
    help: "Create an external worker job.",
  },
  { kind: "task", label: "User task", help: "Create durable human work." },
  {
    kind: "receive",
    label: "Receive task",
    help: "Wait for a correlated message.",
  },
  { kind: "timer", label: "Timer", help: "Wait for a duration." },
  {
    kind: "exclusive_gateway",
    label: "Exclusive gateway",
    help: "Choose one conditional route.",
  },
  {
    kind: "parallel_gateway",
    label: "Parallel gateway",
    help: "Fork or join parallel work.",
  },
  {
    kind: "inclusive_gateway",
    label: "Inclusive gateway",
    help: "Activate matching routes.",
  },
  {
    kind: "subprocess",
    label: "Subprocess",
    help: "Contain child activities.",
  },
] as const;

type EditorNodeData = {
  label: string;
  kind: string;
  kindLabel: string;
  blockID: string;
  sourceKind?: string;
};
type EditorNode = Node<EditorNodeData, "modeler">;
type EditorEdgeData = { label?: string };
type EditorEdge = Edge<EditorEdgeData, "smoothstep">;
type Selection =
  | { type: "block"; id: string }
  | { type: "edge"; id: string }
  | null;
type Issue = { code: string; path: string; id?: string; message: string };
type SnapshotOption = WorkflowSnapshot & { definition: ModelerDefinition };
const MODEL_NODE_TYPES = { modeler: ModelerFlowNode };

export function modelerBlockLabel(
  block: Pick<ModelerBlock, "kind" | "sourceKind">,
) {
  if (block.sourceKind === "boundaryEvent") return "Boundary event";
  if (block.kind === "task") {
    return block.sourceKind === "userTask" ? "User task" : "Task";
  }
  return (
    PALETTE.find((item) => item.kind === block.kind)?.label ??
    block.kind.replaceAll("_", " ")
  );
}

export function ModelerFlowNode({ data, selected }: NodeProps<EditorNode>) {
  const boundaryEvent = data.sourceKind === "boundaryEvent";
  const event = data.kind === "start" || data.kind === "end" || boundaryEvent;
  const gateway = data.kind.endsWith("gateway");
  const subprocess = data.kind === "subprocess";
  const surface = event
    ? "grid h-full w-full place-content-center rounded-full border-[3px] border-primary bg-background text-center shadow-sm"
    : gateway
      ? "relative grid h-full w-full place-content-center text-center"
      : subprocess
        ? "flex h-full w-full flex-col rounded-lg border-2 border-primary/70 bg-primary/5 shadow-sm"
        : "flex h-full w-full flex-col justify-center rounded-lg border border-border bg-card px-3 py-2 text-card-foreground shadow-sm";
  const shape = selected && !gateway ? "ring-2 ring-ring ring-offset-2" : "";

  return (
    <>
      <Handle
        type="target"
        position={Position.Left}
        className="!h-2.5 !w-2.5 !border-2 !border-background !bg-primary"
      />
      <div className={`${surface} ${shape}`}>
        {gateway ? (
          <div
            className={`absolute inset-2 rotate-45 rounded-sm border-2 border-primary/70 bg-background shadow-sm ${selected ? "ring-2 ring-ring ring-offset-2" : ""}`}
          />
        ) : null}
        {event ? (
          <span
            className={`mx-auto mb-0.5 h-2 w-2 rounded-full ${data.kind === "start" ? "bg-primary" : "border border-foreground"}`}
          />
        ) : null}
        <span
          className={`relative z-10 max-w-full text-center text-xs leading-tight font-semibold break-words whitespace-normal ${event ? "max-w-16" : ""}`}
        >
          {data.label}
        </span>
        {data.label.toLowerCase() !== data.kindLabel.toLowerCase() ? (
          <span className="relative z-10 max-w-full truncate text-[10px] text-muted-foreground capitalize">
            {data.kindLabel}
          </span>
        ) : null}
        {subprocess ? (
          <span className="mt-auto px-2 pb-1 text-[10px] text-muted-foreground">
            Nested process
          </span>
        ) : null}
      </div>
      <Handle
        type="source"
        position={Position.Right}
        className="!h-2.5 !w-2.5 !border-2 !border-background !bg-primary"
      />
    </>
  );
}

export function ModelerPage() {
  const [definition, setDefinition] = useState<ModelerDefinition>(() =>
    loadDraft(),
  );
  const [workflowNameDraft, setWorkflowNameDraft] = useState(
    () => loadDraft().name,
  );
  const [past, setPast] = useState<ModelerDefinition[]>([]);
  const [future, setFuture] = useState<ModelerDefinition[]>([]);
  const [selection, setSelection] = useState<Selection>(null);
  const [advancedSource, setAdvancedSource] = useState(() =>
    exportModelerDefinition(definition),
  );
  const [advancedError, setAdvancedError] = useState("");
  const [fileError, setFileError] = useState("");
  const [issues, setIssues] = useState<Issue[]>([]);
  const [importReport, setImportReport] = useState<Record<
    string,
    unknown
  > | null>(null);
  const [validationFingerprint, setValidationFingerprint] = useState("");
  const [validationValid, setValidationValid] = useState(false);
  const [deployedFingerprint, setDeployedFingerprint] = useState("");
  const [savedAt, setSavedAt] = useState("");
  const [selectedWorkflowId, setSelectedWorkflowId] = useState("");
  const [selectedSnapshotId, setSelectedSnapshotId] = useState("");
  const fileInput = useRef<HTMLInputElement>(null);

  const workflows = useWorkflowsQuery();
  const versions = useWorkflowVersions(selectedWorkflowId);
  const snapshot = useSnapshot(selectedSnapshotId);
  const importWorkflow = useImportWorkflowMutation();
  const validateWorkflow = useValidateWorkflowMutation();
  const deployWorkflow = useDeployModelerWorkflowMutation();

  useEffect(() => {
    try {
      localStorage.setItem(
        DRAFT_STORAGE_KEY,
        exportModelerDefinition(definition),
      );
      setSavedAt(new Date().toISOString());
    } catch {
      setFileError(
        "This draft is too large for browser storage. Export JSON to keep a copy.",
      );
    }
    setAdvancedSource(exportModelerDefinition(definition));
    setValidationFingerprint("");
    setValidationValid(false);
    setWorkflowNameDraft(definition.name);
  }, [definition]);

  const workflowOptions = useMemo(
    () => (workflows.data ?? []) as unknown as SnapshotOption[],
    [workflows.data],
  );
  const selectedWorkflow = workflowOptions.find(
    (item) => item.definition.name === selectedWorkflowId,
  );
  const versionOptions = (versions.data ?? []) as unknown as SnapshotOption[];
  const selectedVersion = versionOptions.find(
    (item) => item.snapshotId === selectedSnapshotId,
  );

  const commit = useCallback(
    (next: ModelerDefinition, preserveSelection = false) => {
      setPast((entries) => [...entries, definition]);
      setFuture([]);
      setDefinition(next);
      setIssues([]);
      if (!preserveSelection) setSelection(null);
    },
    [definition],
  );

  function undo() {
    const previous = past.at(-1);
    if (!previous) return;
    setFuture((entries) => [definition, ...entries]);
    setPast((entries) => entries.slice(0, -1));
    setDefinition(previous);
    setIssues([]);
    setSelection(null);
  }

  function redo() {
    const next = future[0];
    if (future.length === 0) return;
    setPast((entries) => [...entries, definition]);
    setFuture((entries) => entries.slice(1));
    setDefinition(next);
    setIssues([]);
    setSelection(null);
  }

  function resetDraft() {
    commit(createBlankDefinition());
    setFileError("");
    setImportReport(null);
    setIssues([]);
  }

  function createPaletteBlock(
    kind: string,
    droppedPosition?: { x: number; y: number },
  ) {
    const base = kind.replaceAll("_", "-");
    let index = 1;
    let id = base;
    while (definition.blocks.some((block) => block.id === id))
      id = `${base}-${++index}`;
    const position: ModelerPosition = {
      x: droppedPosition?.x ?? 180 + ((definition.blocks.length * 100) % 420),
      y: droppedPosition?.y ?? 320 + ((definition.blocks.length * 76) % 420),
      width: kind.endsWith("gateway") ? 92 : kind === "subprocess" ? 560 : 184,
      height: kind.endsWith("gateway") ? 92 : kind === "subprocess" ? 220 : 82,
    };
    const block: ModelerBlock = {
      id,
      title: PALETTE.find((item) => item.kind === kind)?.label ?? kind,
      kind,
      position,
      input: {},
      ...(kind === "service" ? { topic: id } : {}),
      ...(kind === "receive" ? { topic: id } : {}),
      ...(kind === "timer" ? { duration: "PT1H" } : {}),
      ...(kind === "task"
        ? { sourceKind: "userTask", task: id, mode: "manual", humanTask: {} }
        : {}),
      ...(kind === "subprocess" ? { childStart: `${id}-start` } : {}),
      ...(kind === "end" ? { endStatus: "token" } : {}),
    };
    if (kind === "subprocess") {
      const childStartID = `${id}-start`;
      const childEndID = `${id}-end`;
      const subprocess = block;
      const childStart: ModelerBlock = {
        id: childStartID,
        title: "Child start",
        kind: "start",
        parentId: id,
        position: {
          x: position.x + 32,
          y: position.y + 88,
          width: 128,
          height: 64,
        },
        input: {},
        outgoing: [
          { id: `${id}-child-flow`, from: childStartID, to: childEndID },
        ],
      };
      const childEnd: ModelerBlock = {
        id: childEndID,
        title: "Child end",
        kind: "end",
        parentId: id,
        endStatus: "token",
        position: {
          x: position.x + 360,
          y: position.y + 88,
          width: 128,
          height: 64,
        },
        input: {},
      };
      const next = addBlock(
        addBlock(addBlock(definition, subprocess), childStart),
        childEnd,
      );
      commit(next);
    } else {
      commit(addBlock(definition, block));
    }
    setSelection({ type: "block", id });
  }

  async function openFile(event: ChangeEvent<HTMLInputElement>) {
    const file = event.currentTarget.files?.[0];
    event.currentTarget.value = "";
    if (!file) return;
    setFileError("");
    setIssues([]);
    const content = await file.text();
    if (/\.(bpmn|xml)$/i.test(file.name)) {
      try {
        const result = await importWorkflow.mutateAsync({
          filename: file.name,
          content,
        });
        setIssues(result.issues);
        setImportReport(result.report ?? null);
        if (!result.valid || !result.definition) {
          setFileError(
            "This BPMN import has unsupported executable behavior. The current draft was kept; fix the source and import it again.",
          );
          return;
        }
        commit(result.definition);
      } catch (error) {
        setFileError(errorMessage(error, "Could not import BPMN."));
      }
      return;
    }
    try {
      const imported = parseModelerDefinition(content);
      commit(imported);
      setImportReport(null);
      setIssues([]);
    } catch (error) {
      setFileError(
        `Could not read workflow JSON. ${errorMessage(error, "Invalid graph JSON.")}`,
      );
    }
  }

  function exportJSON() {
    const blob = new Blob([exportModelerDefinition(definition)], {
      type: "application/json",
    });
    const url = URL.createObjectURL(blob);
    const anchor = document.createElement("a");
    anchor.href = url;
    anchor.download = `${safeFilename(definition.name)}.orq.json`;
    anchor.click();
    URL.revokeObjectURL(url);
  }

  async function validateDraft() {
    setIssues([]);
    setFileError("");
    try {
      const result = await validateWorkflow.mutateAsync(definition);
      setIssues(result.issues);
      setValidationFingerprint(JSON.stringify(definition));
      setValidationValid(result.valid);
      if (!result.valid && !result.issues.length) {
        setFileError("The graph did not pass validation.");
      }
    } catch (error) {
      setFileError(errorMessage(error, "Could not validate workflow."));
      setValidationFingerprint("");
      setValidationValid(false);
    }
  }

  async function deployDraft() {
    const draftFingerprint = JSON.stringify(definition);
    if (
      !validationValid ||
      validationFingerprint !== draftFingerprint ||
      issues.length > 0
    )
      return;
    setFileError("");
    try {
      await deployWorkflow.mutateAsync(definition);
      setDeployedFingerprint(draftFingerprint);
    } catch (error) {
      setFileError(errorMessage(error, "Could not deploy workflow."));
    }
  }

  async function loadSelectedSnapshot() {
    if (!snapshot.data) return;
    commit(snapshot.data.definition as unknown as ModelerDefinition);
    setFileError("");
    setIssues([]);
  }

  function applyAdvancedJSON() {
    setAdvancedError("");
    try {
      commit(parseModelerDefinition(advancedSource));
    } catch (error) {
      setAdvancedError(
        `Advanced JSON is invalid. ${errorMessage(error, "Invalid graph JSON.")}`,
      );
    }
  }

  const selectedBlock =
    selection?.type === "block"
      ? definition.blocks.find((block) => block.id === selection.id)
      : undefined;
  const selectedEdge =
    selection?.type === "edge"
      ? definition.blocks
          .flatMap((block) => block.outgoing ?? [])
          .find((edge) => edge.id === selection.id)
      : undefined;
  const canDeploy =
    validationValid &&
    validationFingerprint === JSON.stringify(definition) &&
    issues.length === 0 &&
    !validateWorkflow.isPending &&
    !deployWorkflow.isPending;

  return (
    <main className="flex h-screen min-h-[36rem] flex-col bg-background text-foreground">
      <header className="flex flex-wrap items-center gap-2 border-b px-3 py-2 lg:px-5">
        <Workflow className="h-5 w-5 text-primary" />
        <h1 className="mr-2 text-lg font-semibold">Workflow modeler</h1>
        <Field className="min-w-48 flex-1 sm:max-w-xs">
          <FieldLabel className="sr-only" htmlFor="workflow-name">
            Workflow name
          </FieldLabel>
          <Input
            id="workflow-name"
            aria-label="Workflow name"
            value={workflowNameDraft}
            onChange={(event) => setWorkflowNameDraft(event.target.value)}
            onBlur={() => {
              if (workflowNameDraft !== definition.name)
                commit({ ...definition, name: workflowNameDraft });
            }}
            onKeyDown={(event) => {
              if (event.key === "Enter") event.currentTarget.blur();
            }}
          />
        </Field>
        <div className="ml-auto flex flex-wrap items-center gap-1.5">
          <Button asChild variant="ghost" size="sm">
            <Link to="/">
              <ArrowLeft />
              Console
            </Link>
          </Button>
          <Button variant="outline" size="sm" onClick={resetDraft}>
            <FilePlus2 />
            New workflow
          </Button>
          <Button
            variant="outline"
            size="sm"
            onClick={() => fileInput.current?.click()}
          >
            <Upload />
            Open workflow
          </Button>
          <input
            ref={fileInput}
            type="file"
            accept=".orq.json,.json,.bpmn,.xml,application/json,application/xml,text/xml"
            className="sr-only"
            aria-label="Open workflow file"
            onChange={(event) => void openFile(event)}
          />
          <Button variant="outline" size="sm" onClick={exportJSON}>
            <ArrowDownToLine />
            Export JSON
          </Button>
          <Button
            variant="outline"
            size="icon-sm"
            aria-label="Undo"
            title="Undo"
            disabled={!past.length}
            onClick={undo}
          >
            <Undo2 />
          </Button>
          <Button
            variant="outline"
            size="icon-sm"
            aria-label="Redo"
            title="Redo"
            disabled={!future.length}
            onClick={redo}
          >
            <Redo2 />
          </Button>
          <Button
            variant="secondary"
            size="sm"
            disabled={validateWorkflow.isPending}
            onClick={() => void validateDraft()}
          >
            <Check />
            Validate
          </Button>
          <Button
            size="sm"
            disabled={!canDeploy}
            title={
              canDeploy
                ? "Deploy this validated draft"
                : "Validate the current draft before deploying"
            }
            onClick={() => void deployDraft()}
          >
            <ArrowUpFromLine />
            Deploy
          </Button>
        </div>
      </header>

      <div className="flex flex-wrap items-center gap-2 border-b bg-muted/30 px-3 py-2 lg:px-5">
        <Field className="w-56">
          <FieldLabel className="sr-only" htmlFor="modeler-existing-workflow">
            Load deployed workflow
          </FieldLabel>
          <Select
            value={selectedWorkflowId || undefined}
            onValueChange={(value) => {
              setSelectedWorkflowId(value);
              setSelectedSnapshotId("");
            }}
          >
            <SelectTrigger
              id="modeler-existing-workflow"
              aria-label="Load deployed workflow"
            >
              <SelectValue placeholder="Load deployed workflow" />
            </SelectTrigger>
            <SelectContent>
              {workflowOptions.map((item) => (
                <SelectItem
                  key={item.definition.name}
                  value={item.definition.name}
                >
                  {item.definition.name}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </Field>
        <Field className="w-64">
          <FieldLabel className="sr-only" htmlFor="modeler-existing-version">
            Workflow version
          </FieldLabel>
          <Select
            value={selectedSnapshotId || undefined}
            onValueChange={setSelectedSnapshotId}
          >
            <SelectTrigger
              id="modeler-existing-version"
              aria-label="Workflow version"
            >
              <SelectValue placeholder="Choose version" />
            </SelectTrigger>
            <SelectContent>
              {versionOptions.map((item) => (
                <SelectItem key={item.snapshotId} value={item.snapshotId}>
                  Revision {item.revision} · {item.snapshotId.slice(0, 12)}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </Field>
        <Button
          size="sm"
          variant="outline"
          disabled={!selectedVersion || snapshot.isLoading}
          onClick={() => void loadSelectedSnapshot()}
        >
          Load version into draft
        </Button>
        {workflows.error ? (
          <p className="text-sm text-destructive">{workflows.error.message}</p>
        ) : null}
        {versions.error ? (
          <p className="text-sm text-destructive">{versions.error.message}</p>
        ) : null}
        {selectedWorkflow ? (
          <Badge variant="outline">
            Active rev {selectedWorkflow.revision}
          </Badge>
        ) : null}
        <span className="ml-auto text-xs text-muted-foreground">
          {savedAt
            ? `Draft saved ${new Date(savedAt).toLocaleTimeString()}`
            : "Draft stored in this browser"}
        </span>
      </div>

      {fileError ? (
        <Alert variant="destructive" className="mx-3 mt-2 lg:mx-5">
          <AlertCircle />
          <AlertTitle>Modeler action failed</AlertTitle>
          <AlertDescription>{fileError}</AlertDescription>
        </Alert>
      ) : null}
      {issues.length > 0 ? <IssueList issues={issues} /> : null}
      {importReport ? (
        <details className="mx-3 mt-2 rounded-md border px-3 py-2 text-sm lg:mx-5">
          <summary className="cursor-pointer">Import report</summary>
          <pre className="mt-2 max-h-40 overflow-auto text-xs">
            {JSON.stringify(importReport, null, 2)}
          </pre>
        </details>
      ) : null}
      {deployWorkflow.data &&
      deployedFingerprint === JSON.stringify(definition) ? (
        <Alert className="mx-3 mt-2 lg:mx-5">
          <Check />
          <AlertTitle>Workflow deployed</AlertTitle>
          <AlertDescription>
            Revision {deployWorkflow.data.snapshot.revision} · snapshot{" "}
            {deployWorkflow.data.snapshot.snapshotId}
          </AlertDescription>
        </Alert>
      ) : null}

      <div className="grid min-h-0 flex-1 grid-cols-1 grid-rows-[9.5rem_minmax(0,1fr)_minmax(0,0.65fr)] lg:grid-cols-[13rem_minmax(20rem,1fr)_22rem] lg:grid-rows-1">
        <Palette onAdd={createPaletteBlock} />
        <section
          className="relative min-h-0 overflow-hidden border-x"
          aria-label="Workflow graph editor"
        >
          <ReactFlowProvider>
            <EditableGraph
              definition={definition}
              selection={selection}
              onSelection={setSelection}
              onCommit={commit}
              onAddAt={(kind, position) => createPaletteBlock(kind, position)}
            />
          </ReactFlowProvider>
        </section>
        <Inspector
          definition={definition}
          block={selectedBlock}
          edge={selectedEdge}
          onBlockChange={(patch) =>
            selectedBlock &&
            commit(updateBlock(definition, selectedBlock.id, patch), true)
          }
          onEdgeChange={(patch) =>
            selectedEdge &&
            commit(updateEdge(definition, selectedEdge.id, patch), true)
          }
          onDelete={() => {
            if (selection?.type === "block")
              commit(deleteBlock(definition, selection.id));
            if (selection?.type === "edge")
              commit(deleteEdge(definition, selection.id));
          }}
          advancedSource={advancedSource}
          advancedError={advancedError}
          onAdvancedSource={setAdvancedSource}
          onApplyAdvanced={applyAdvancedJSON}
        />
      </div>
    </main>
  );
}

function EditableGraph(props: {
  definition: ModelerDefinition;
  selection: Selection;
  onSelection: (selection: Selection) => void;
  onCommit: (definition: ModelerDefinition) => void;
  onAddAt: (kind: string, position: { x: number; y: number }) => void;
}) {
  const { screenToFlowPosition, fitView } = useReactFlow<
    EditorNode,
    EditorEdge
  >();
  const canvasBlocks = props.definition.blocks as unknown as WorkflowBlock[];
  const layout = useMemo(() => layoutBlocks(canvasBlocks), [canvasBlocks]);
  const absolute = useMemo(
    () => new Map(layout.map((item) => [item.block.id, item])),
    [layout],
  );
  const baseNodes = useMemo<EditorNode[]>(() => {
    const depth = (block: WorkflowBlock, seen = new Set<string>()): number => {
      if (!block.parentId || seen.has(block.id)) return 0;
      const parent = canvasBlocks.find((item) => item.id === block.parentId);
      return parent ? 1 + depth(parent, new Set([...seen, block.id])) : 0;
    };
    return [...layout]
      .sort((a, b) => depth(a.block) - depth(b.block))
      .map(({ block, x, y, width, height }) => {
        const parent = block.parentId
          ? absolute.get(block.parentId)
          : undefined;
        const id = block.id;
        const event =
          block.kind === "start" ||
          block.kind === "end" ||
          block.sourceKind === "boundaryEvent";
        return {
          id,
          type: "modeler",
          ...(parent
            ? { parentId: block.parentId, extent: "parent" as const }
            : {}),
          sourcePosition: Position.Right,
          targetPosition: Position.Left,
          position: parent ? { x: x - parent.x, y: y - parent.y } : { x, y },
          data: {
            label: block.title,
            kind: block.kind,
            kindLabel: modelerBlockLabel(block),
            blockID: id,
            sourceKind: block.sourceKind,
          },
          selected:
            props.selection?.type === "block" && props.selection.id === id,
          style: {
            width: event
              ? 64
              : Math.max(width, block.kind.endsWith("gateway") ? 78 : 116),
            height: event
              ? 64
              : Math.max(height, block.kind.endsWith("gateway") ? 78 : 62),
          },
          draggable: true,
          selectable: true,
        };
      });
  }, [absolute, canvasBlocks, layout, props.selection]);
  const baseEdges = useMemo<EditorEdge[]>(
    () =>
      props.definition.blocks.flatMap((block) =>
        (block.outgoing ?? []).map((edge, index) => ({
          id: edge.id || `${block.id}-edge-${index + 1}`,
          source: edge.from || block.id,
          target: edge.to,
          type: "smoothstep",
          label:
            edge.label ??
            edge.condition ??
            (edge.default ? "default" : undefined),
          data: { label: edge.label },
          selected:
            props.selection?.type === "edge" && props.selection.id === edge.id,
          markerEnd: { type: MarkerType.ArrowClosed },
        })),
      ),
    [props.definition.blocks, props.selection],
  );

  const [nodes, setNodes] = useState<EditorNode[]>(baseNodes);
  const [edges, setEdges] = useState<EditorEdge[]>(baseEdges);
  useEffect(() => setNodes(baseNodes), [baseNodes]);
  useEffect(() => setEdges(baseEdges), [baseEdges]);
  useEffect(() => {
    void fitView({ padding: 0.2 });
  }, [baseNodes.length, fitView]);

  const onNodesChange = useCallback(
    (changes: NodeChange<EditorNode>[]) => {
      setNodes((current) => applyNodeChanges(changes, current));
      const removed = changes.find((change) => change.type === "remove");
      if (removed?.type === "remove")
        props.onCommit(deleteBlock(props.definition, removed.id));
    },
    [props],
  );
  const onEdgesChange = useCallback(
    (changes: EdgeChange<EditorEdge>[]) => {
      setEdges((current) => applyEdgeChanges(changes, current));
      for (const change of changes) {
        if (change.type === "remove")
          props.onCommit(deleteEdge(props.definition, change.id));
      }
    },
    [props],
  );

  function onConnect(connection: Connection) {
    if (!connection.source || !connection.target) return;
    const id = newEdgeID(
      props.definition,
      connection.source,
      connection.target,
    );
    props.onCommit(
      connectBlocks(props.definition, connection.source, connection.target, id),
    );
    props.onSelection({ type: "edge", id });
  }

  function onNodeDragStop(_event: unknown, node: EditorNode) {
    const parent = node.parentId ? absolute.get(node.parentId) : undefined;
    const position = parent
      ? { x: node.position.x + parent.x, y: node.position.y + parent.y }
      : node.position;
    props.onCommit(updateBlockPosition(props.definition, node.id, position));
  }

  function onDrop(event: DragEvent<HTMLElement>) {
    event.preventDefault();
    const kind = event.dataTransfer.getData("application/orqflow-node");
    if (!kind) return;
    const position = screenToFlowPosition({
      x: event.clientX,
      y: event.clientY,
    });
    props.onAddAt(kind, position);
  }

  return (
    <ReactFlow
      nodeTypes={MODEL_NODE_TYPES}
      nodes={nodes}
      edges={edges}
      onNodesChange={onNodesChange}
      onEdgesChange={onEdgesChange}
      onConnect={onConnect}
      onNodeClick={(_event, node) =>
        props.onSelection({ type: "block", id: node.id })
      }
      onEdgeClick={(_event, edge) =>
        props.onSelection({ type: "edge", id: edge.id })
      }
      onPaneClick={() => props.onSelection(null)}
      onNodeDragStop={onNodeDragStop}
      onDragOver={(event) => {
        event.preventDefault();
        event.dataTransfer.dropEffect = "copy";
      }}
      onDrop={onDrop}
      fitView={false}
      minZoom={0.15}
      maxZoom={1.8}
      deleteKeyCode={null}
      aria-label="Workflow graph editor"
    >
      <Background />
      <Controls />
      <MiniMap className="hidden lg:block" pannable zoomable />
    </ReactFlow>
  );
}

function Palette({ onAdd }: { onAdd: (kind: string) => void }) {
  return (
    <aside
      className="flex max-h-44 min-h-0 flex-col gap-2 overflow-hidden p-3 lg:max-h-none lg:overflow-y-auto"
      aria-label="Workflow palette"
    >
      <div>
        <h2 className="text-sm font-semibold">Add activity</h2>
        <p className="hidden text-xs text-muted-foreground lg:block">
          Choose a block, then connect it on the canvas.
        </p>
      </div>
      <div className="flex gap-2 overflow-x-auto pb-1 lg:grid lg:grid-cols-1 lg:overflow-x-visible lg:pb-0">
        {PALETTE.map((item) => (
          <Button
            key={item.kind}
            type="button"
            variant="outline"
            className="h-auto min-w-36 shrink-0 justify-start px-2 py-2 text-left lg:min-w-0"
            title={item.help}
            aria-label={`Add ${item.label}`}
            draggable
            onDragStart={(event) =>
              event.dataTransfer.setData("application/orqflow-node", item.kind)
            }
            onClick={() => onAdd(item.kind)}
          >
            <span className="min-w-0">
              <span className="block truncate text-xs font-medium">
                {item.label}
              </span>
              <span className="block truncate text-[10px] font-normal text-muted-foreground">
                {item.help}
              </span>
            </span>
          </Button>
        ))}
      </div>
      <p className="mt-auto hidden text-xs text-muted-foreground lg:block">
        Drag nodes to position them. Connect from a right handle to a left
        handle. Select a node or route to edit its properties.
      </p>
    </aside>
  );
}

function Inspector(props: {
  definition: ModelerDefinition;
  block?: ModelerBlock;
  edge?: ModelerEdge;
  onBlockChange: (patch: Record<string, unknown>) => void;
  onEdgeChange: (patch: Record<string, unknown>) => void;
  onDelete: () => void;
  advancedSource: string;
  advancedError: string;
  onAdvancedSource: (source: string) => void;
  onApplyAdvanced: () => void;
}) {
  const [localAdvanced, setLocalAdvanced] = useState(false);
  useEffect(() => {
    setLocalAdvanced(false);
  }, [props.block?.id, props.edge?.id]);
  return (
    <aside
      className="min-h-0 overflow-y-auto border-t p-3 lg:border-t-0 lg:border-l"
      aria-label="Properties inspector"
    >
      <div className="mb-3 flex items-center justify-between gap-2">
        <div>
          <h2 className="text-sm font-semibold">Properties</h2>
          <p className="text-xs text-muted-foreground">
            Edits preserve other graph fields.
          </p>
        </div>
        {props.block || props.edge ? (
          <Button
            size="icon-sm"
            variant="ghost"
            aria-label="Delete selected element"
            title="Delete selected element"
            onClick={props.onDelete}
          >
            <Trash2 />
          </Button>
        ) : null}
      </div>
      <Tabs
        value={localAdvanced ? "advanced" : "properties"}
        onValueChange={(value) => setLocalAdvanced(value === "advanced")}
      >
        <TabsList className="w-full">
          <TabsTrigger value="properties" className="flex-1">
            Properties
          </TabsTrigger>
          <TabsTrigger value="advanced" className="flex-1">
            Advanced JSON
          </TabsTrigger>
        </TabsList>
        <TabsContent value="properties" className="space-y-3">
          {props.block ? (
            <BlockFields block={props.block} onChange={props.onBlockChange} />
          ) : null}
          {props.edge ? (
            <EdgeFields edge={props.edge} onChange={props.onEdgeChange} />
          ) : null}
          {!props.block && !props.edge ? (
            <p className="py-6 text-sm text-muted-foreground">
              Select an activity or route to inspect its properties.
            </p>
          ) : null}
        </TabsContent>
        <TabsContent value="advanced" className="space-y-3">
          <p className="text-xs text-muted-foreground">
            Edit the complete graph JSON. This is the lossless path for scopes,
            boundary events and source-specific properties.
          </p>
          <Field>
            <FieldLabel htmlFor="advanced-graph-json">
              Full workflow JSON
            </FieldLabel>
            <Textarea
              id="advanced-graph-json"
              value={props.advancedSource}
              onChange={(event) => props.onAdvancedSource(event.target.value)}
              className="min-h-[24rem] font-mono text-xs"
              spellCheck={false}
            />
          </Field>
          {props.advancedError ? (
            <Alert variant="destructive">
              <AlertDescription>{props.advancedError}</AlertDescription>
            </Alert>
          ) : null}
          <Button size="sm" onClick={props.onApplyAdvanced}>
            Apply JSON changes
          </Button>
        </TabsContent>
      </Tabs>
    </aside>
  );
}

function BlockFields(props: {
  block: ModelerBlock;
  onChange: (patch: Record<string, unknown>) => void;
}) {
  const block = props.block;
  const humanTask = isRecord(block.humanTask) ? block.humanTask : undefined;
  return (
    <div className="space-y-3">
      <Badge variant="outline">
        {block.sourceKind ? `${block.sourceKind} · ` : ""}
        {block.kind}
      </Badge>
      <PropertyInput
        label="Block ID"
        value={block.id}
        disabled
        description="IDs are stable references used by routes and mappings."
      />
      <PropertyInput
        label="Title"
        value={block.title}
        onChange={(title) => props.onChange({ title })}
      />
      <PropertyInput
        label="Parent scope ID"
        value={block.parentId ?? ""}
        onChange={(parentId) =>
          props.onChange({ parentId: parentId || undefined })
        }
      />
      <PropertyInput
        label="Child start ID"
        value={block.childStart ?? ""}
        onChange={(childStart) =>
          props.onChange({ childStart: childStart || undefined })
        }
      />
      {needsTopic(block.kind) ? (
        <PropertyInput
          label="Topic"
          value={String(block.topic ?? "")}
          onChange={(topic) => props.onChange({ topic })}
        />
      ) : null}
      {block.sourceKind === "userTask" ? (
        <PropertyInput
          label="Topic"
          value={String(block.task ?? "")}
          onChange={(task) => props.onChange({ task })}
        />
      ) : null}
      {block.kind === "timer" || block.duration !== undefined ? (
        <PropertyInput
          label="Duration"
          value={String(block.duration ?? "")}
          onChange={(duration) => props.onChange({ duration })}
          description="Use a supported duration such as PT30M or 10s."
        />
      ) : null}
      {humanTask ? (
        <div className="space-y-2 rounded-md border p-2">
          <p className="text-xs font-semibold">Human task details</p>
          <PropertyInput
            label="Assignee"
            value={String(humanTask.assignee ?? "")}
            onChange={(assignee) =>
              props.onChange({ humanTask: { ...humanTask, assignee } })
            }
          />
          <PropertyInput
            label="Candidate groups"
            value={String(humanTask.candidateGroups ?? "")}
            onChange={(candidateGroups) =>
              props.onChange({ humanTask: { ...humanTask, candidateGroups } })
            }
          />
          <PropertyInput
            label="Form key"
            value={String(humanTask.formKey ?? "")}
            onChange={(formKey) =>
              props.onChange({ humanTask: { ...humanTask, formKey } })
            }
          />
        </div>
      ) : null}
      {Array.isArray(block.inputMappings) ||
      Array.isArray(block.outputMappings) ? (
        <FieldDescription>
          Input/output mappings are preserved. Edit them in Advanced JSON.
        </FieldDescription>
      ) : null}
      {block.position ? (
        <p className="text-xs text-muted-foreground">
          Diagram position {Math.round(block.position.x)},{" "}
          {Math.round(block.position.y)} · {block.position.width}×
          {block.position.height}
        </p>
      ) : null}
    </div>
  );
}

function EdgeFields(props: {
  edge: ModelerEdge;
  onChange: (patch: Record<string, unknown>) => void;
}) {
  return (
    <div className="space-y-3">
      <Badge variant="outline">Sequence flow</Badge>
      <PropertyInput label="Route ID" value={props.edge.id} disabled />
      <PropertyInput
        label="Label"
        value={String(props.edge.label ?? "")}
        onChange={(label) => props.onChange({ label })}
      />
      <PropertyInput
        label="Condition"
        value={String(props.edge.condition ?? "")}
        onChange={(condition) => props.onChange({ condition })}
        description="Use the graph expression language for executable conditions."
      />
      <Field>
        <FieldLabel htmlFor="edge-default">Default route</FieldLabel>
        <Select
          value={props.edge.default ? "yes" : "no"}
          onValueChange={(value) =>
            props.onChange({ default: value === "yes" })
          }
        >
          <SelectTrigger id="edge-default" aria-label="Default route">
            <SelectValue />
          </SelectTrigger>
          <SelectContent>
            <SelectItem value="no">No</SelectItem>
            <SelectItem value="yes">Yes</SelectItem>
          </SelectContent>
        </Select>
      </Field>
      <PropertyInput
        label="Loop role"
        value={String(props.edge.loopRole ?? "")}
        onChange={(loopRole) =>
          props.onChange({ loopRole: loopRole || undefined })
        }
        description="Repeat or exit for loop gateways."
      />
      <PropertyInput
        label="Arrival ID"
        value={String(props.edge.arrivalId ?? "")}
        onChange={(arrivalId) =>
          props.onChange({ arrivalId: arrivalId || undefined })
        }
      />
      <PropertyInput
        label="Wait topic"
        value={String(props.edge.waitTopic ?? "")}
        onChange={(waitTopic) => props.onChange({ waitTopic })}
      />
      <PropertyInput
        label="Duration"
        value={String(props.edge.duration ?? "")}
        onChange={(duration) => props.onChange({ duration })}
      />
      <p className="text-xs text-muted-foreground">
        {props.edge.from} → {props.edge.to}
      </p>
    </div>
  );
}

function PropertyInput(props: {
  label: string;
  value: string;
  onChange?: (value: string) => void;
  disabled?: boolean;
  description?: string;
}) {
  const id = `modeler-${props.label.toLowerCase().replaceAll(/[^a-z0-9]+/g, "-")}`;
  return (
    <Field>
      <FieldLabel htmlFor={id}>{props.label}</FieldLabel>
      <Input
        id={id}
        aria-label={props.label}
        value={props.value}
        disabled={props.disabled}
        onChange={(event) => props.onChange?.(event.target.value)}
      />
      {props.description ? (
        <FieldDescription>{props.description}</FieldDescription>
      ) : null}
    </Field>
  );
}

function IssueList({ issues }: { issues: Issue[] }) {
  return (
    <Alert variant="destructive" className="mx-3 mt-2 lg:mx-5">
      <AlertCircle />
      <AlertTitle>
        {issues.length} validation issue{issues.length === 1 ? "" : "s"}
      </AlertTitle>
      <AlertDescription>
        <ul className="mt-1 list-disc space-y-1 pl-5">
          {issues.map((issue, index) => (
            <li key={`${issue.code}:${issue.path}:${index}`}>
              <span className="font-mono text-xs">
                {issue.path || issue.id || issue.code}
              </span>
              : {issue.message}
            </li>
          ))}
        </ul>
      </AlertDescription>
    </Alert>
  );
}

function newEdgeID(
  definition: ModelerDefinition,
  source: string,
  target: string,
) {
  const existing = new Set(
    definition.blocks.flatMap((block) =>
      (block.outgoing ?? []).map((edge) => edge.id),
    ),
  );
  const stem = `${source}-to-${target}`;
  let id = stem;
  let index = 2;
  while (existing.has(id)) id = `${stem}-${index++}`;
  return id;
}

function needsTopic(kind: string) {
  return kind === "service" || kind === "receive";
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === "object" && !Array.isArray(value);
}

function safeFilename(value: string) {
  return value.trim().replaceAll(/[^A-Za-z0-9._-]+/g, "-") || "workflow";
}

function errorMessage(error: unknown, fallback: string) {
  return error instanceof Error ? error.message : fallback;
}

function loadDraft(): ModelerDefinition {
  try {
    const stored = localStorage.getItem(DRAFT_STORAGE_KEY);
    if (stored) return parseModelerDefinition(stored);
  } catch {
    // A malformed browser draft should not prevent opening the modeler.
  }
  return createBlankDefinition();
}
