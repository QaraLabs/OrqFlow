import type {
  Connection,
  Edge,
  EdgeProps,
  EdgeTypes,
  Node,
  NodeChange,
  NodeProps,
  NodeTypes,
  ReactFlowInstance,
  Viewport,
} from "@xyflow/react";
import type { CSSProperties, DragEvent } from "react";

import {
  Background,
  BaseEdge,
  Controls,
  EdgeLabelRenderer,
  Handle,
  MarkerType,
  Panel,
  Position,
  ReactFlow,
} from "@xyflow/react";
import { memo, useEffect, useMemo, useRef, useState } from "react";

import {
  BaseNode,
  BaseNodeContent,
  BaseNodeHeader,
  BaseNodeHeaderTitle,
} from "@/components/base-node";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

import type { RoutedHandle } from "./flow-layout";
import type { PaletteBlockKind } from "./modeler-flow-graph";
import type { BlockStatus, ExecutionStatus, RequestStatus } from "./status";
import type { WorkflowBlock } from "./types";

import {
  blockKindLabel,
  blockMarker,
  blockTopicLabel,
  isCompactBlockKind,
  isGatewayBlockKind,
} from "./block-metadata";
import { layoutBlocks, routeEdges, snap } from "./flow-layout";
import {
  clearModelerBlockDrag,
  currentModelerBlockDrag,
  MODELER_BLOCK_DRAG_MIME,
} from "./modeler-flow-graph";

const MIN_ZOOM = 0.25;
const MAX_ZOOM = 1.7;
const FIT_VIEW_MIN_ZOOM = 0.88;
const ZOOM_PERCENT = 100;
const ACTIVE_EDGE_OPACITY = 1;
const INACTIVE_EDGE_OPACITY = 0.82;
const ACTIVE_EDGE_WIDTH = 3.5;
const INACTIVE_EDGE_WIDTH = 2.5;
const ACTIVE_DEFAULT_MARKER_OPACITY = 0.9;
const INACTIVE_DEFAULT_MARKER_OPACITY = 0.62;
const DEFAULT_MARKER_WIDTH = 2.5;
const CONDITION_POPOVER_X_OFFSET = 96;
const CONDITION_POPOVER_Y_OFFSET = 52;
const CONDITION_POPOVER_WITH_ANNOTATION_Y_OFFSET = 76;
const FIT_VIEW_PADDING = 0.2;
const FIT_VIEW_DURATION_MS = 220;
const FLOW_TYPES_REGISTRY = "__orqflowWorkflowFlowTypes";
const HANDLE_SIZE = 12;

export type FlowToken = {
  requestId: string;
  blockId: string;
  status: ExecutionStatus | BlockStatus | RequestStatus;
  tone: "active" | "incident";
  updatedAt: string;
  wakeUpAt?: string;
  attempts?: number;
};

type WorkflowNodeData = {
  block: WorkflowBlock;
  sourceHandles: RoutedHandle[];
  targetHandles: RoutedHandle[];
  tokens: FlowToken[];
  mode: "readonly" | "modeler";
  now?: string;
};

type WorkflowNode = Node<WorkflowNodeData, "workflow">;

type WorkflowEdgeData = {
  label?: string;
  condition?: string;
  default?: boolean;
  annotation?: string;
  loopRole?: string;
  delay?: string;
  path: string;
  labelX: number;
  labelY: number;
  annotationX: number;
  annotationY: number;
  defaultMarker?: {
    x1: number;
    y1: number;
    x2: number;
    y2: number;
  };
  hovered: boolean;
  editable: boolean;
  onHoverChange?: (hovered: boolean) => void;
  onSelect?: () => void;
};

type WorkflowEdge = Edge<WorkflowEdgeData, "workflow">;
type DragPosition = { x: number; y: number };
type EdgeSelection = {
  edgeId: string;
  from: string;
  to: string;
  annotation: string;
};
type FlowTypesRegistry = {
  nodeTypes: NodeTypes;
  edgeTypes: EdgeTypes;
};

type FlowCanvasSharedProps = {
  blocks: WorkflowBlock[];
  framed?: boolean;
};

type RuntimeFlowCanvasProps = FlowCanvasSharedProps & {
  tokens?: FlowToken[];
  now?: string;
  onSelectBlock?: (blockId: string) => void;
};

type ModelerFlowCanvasProps = FlowCanvasSharedProps & {
  onSelectBlock?: (blockId: string) => void;
  onSelectEdge?: (edge: EdgeSelection) => void;
  onBeginBlockMove?: () => void;
  onMoveBlock?: (blockId: string, position: { x: number; y: number }) => void;
  onConnect?: (connection: { from: string; to: string }) => void;
  onDropBlock?: (
    kind: PaletteBlockKind,
    position: { x: number; y: number },
  ) => void;
};

type FlowCanvasBaseProps =
  | (RuntimeFlowCanvasProps & { mode: "readonly" })
  | (ModelerFlowCanvasProps & { mode: "modeler" });

declare global {
  var __orqflowWorkflowFlowTypes: FlowTypesRegistry | undefined;
}

export function FlowCanvas(props: RuntimeFlowCanvasProps) {
  return <RuntimeFlowCanvas {...props} />;
}

export function RuntimeFlowCanvas(props: RuntimeFlowCanvasProps) {
  return <FlowCanvasBase {...props} mode="readonly" />;
}

export function ModelerFlowCanvas(props: ModelerFlowCanvasProps) {
  return <FlowCanvasBase {...props} mode="modeler" />;
}

function FlowCanvasBase(props: FlowCanvasBaseProps) {
  const mode = props.mode;
  const modelerProps = mode === "modeler" ? props : null;
  const runtimeProps = mode === "readonly" ? props : null;
  const [zoom, setZoom] = useState(1);
  const [instance, setInstance] = useState<ReactFlowInstance<
    WorkflowNode,
    WorkflowEdge
  > | null>(null);
  const flowTypes = stableFlowTypes();
  const [dragPositions, setDragPositions] = useState<
    Record<string, DragPosition | undefined>
  >({});
  const dragFrameRef = useRef<number | null>(null);
  const pendingDragPositionRef = useRef<{
    blockId: string;
    position: DragPosition;
  } | null>(null);
  const [hoveredEdgeId, setHoveredEdgeId] = useState<string | null>(null);
  const blockStructureKey = useMemo(
    () =>
      props.blocks
        .map((block) =>
          [
            block.id,
            block.kind,
            (block.outgoing ?? [])
              .map((edge) => `${edge.id}:${edge.to}`)
              .join(","),
          ].join("|"),
        )
        .join("::"),
    [props.blocks],
  );
  const tokensByBlock = useMemo(
    () => groupTokensByBlock(runtimeProps?.tokens ?? []),
    [runtimeProps?.tokens],
  );
  const baseCanvasNodes = useMemo(
    () => layoutBlocks(props.blocks),
    [props.blocks],
  );
  const canvasNodes = useMemo(
    () =>
      baseCanvasNodes.map((node) => {
        const position = dragPositions[node.block.id];
        return position ? { ...node, x: position.x, y: position.y } : node;
      }),
    [baseCanvasNodes, dragPositions],
  );
  const routedEdges = useMemo(() => routeEdges(canvasNodes), [canvasNodes]);
  const handlesByNode = useMemo(() => {
    const handles = new Map<
      string,
      { sourceHandles: RoutedHandle[]; targetHandles: RoutedHandle[] }
    >();
    for (const edge of routedEdges) {
      const source = handles.get(edge.from) ?? {
        sourceHandles: [],
        targetHandles: [],
      };
      source.sourceHandles.push(edge.sourceHandle);
      handles.set(edge.from, source);

      const target = handles.get(edge.to) ?? {
        sourceHandles: [],
        targetHandles: [],
      };
      target.targetHandles.push(edge.targetHandle);
      handles.set(edge.to, target);
    }
    return handles;
  }, [routedEdges]);
  const nodes = useMemo<WorkflowNode[]>(
    () =>
      canvasNodes.map(({ block, x, y, width, height }) => {
        const sourceHandles = mergeNodeHandles(
          handlesByNode.get(block.id)?.sourceHandles,
          defaultSourceHandles(block, mode),
        );
        const targetHandles =
          block.id === "start"
            ? []
            : mergeNodeHandles(
                handlesByNode.get(block.id)?.targetHandles,
                defaultTargetHandles(block, mode),
              );
        return {
          id: block.id,
          type: "workflow",
          position: { x, y },
          data: {
            block,
            sourceHandles,
            targetHandles,
            tokens: tokensByBlock.get(block.id) ?? [],
            mode,
            now: runtimeProps?.now,
          },
          draggable: mode === "modeler",
          selectable: true,
          focusable: true,
          measured: { width, height },
          handles: nodeHandles(width, height, isGatewayBlockKind(block.kind), [
            ...targetHandles.map((handle) => ({
              ...handle,
              type: "target" as const,
            })),
            ...sourceHandles.map((handle) => ({
              ...handle,
              type: "source" as const,
            })),
          ]),
          style: { width, height },
          ariaLabel: `${block.title} ${blockKindLabel(block.kind)} block`,
        };
      }),
    [canvasNodes, handlesByNode, mode, runtimeProps?.now, tokensByBlock],
  );
  const edges = useMemo<WorkflowEdge[]>(
    () =>
      routedEdges.map((edge) => {
        const editable = mode === "modeler" && edge.from !== "start";
        return {
          id: edge.id,
          type: "workflow",
          source: edge.from,
          target: edge.to,
          selectable: true,
          data: {
            label: edge.label,
            condition: edge.condition,
            default: edge.default,
            annotation: edge.annotation,
            loopRole: edge.loopRole,
            delay: edge.delay,
            path: edge.path,
            labelX: edge.labelX,
            labelY: edge.labelY,
            annotationX: edge.annotationX,
            annotationY: edge.annotationY,
            defaultMarker: edge.defaultMarker,
            hovered: hoveredEdgeId === edge.id,
            editable,
            onHoverChange: (hovered) =>
              setHoveredEdgeId((current) =>
                hovered ? edge.id : current === edge.id ? null : current,
              ),
            onSelect:
              editable && modelerProps?.onSelectEdge
                ? () =>
                    modelerProps.onSelectEdge?.({
                      edgeId: edge.id,
                      from: edge.from,
                      to: edge.to,
                      annotation: edge.annotation ?? "",
                    })
                : undefined,
          },
          markerEnd: {
            type: MarkerType.ArrowClosed,
            color: "hsl(var(--foreground))",
            width: 16,
            height: 16,
          },
        };
      }),
    [hoveredEdgeId, mode, modelerProps?.onSelectEdge, routedEdges],
  );

  function focusFlowStart() {
    if (canvasNodes.length === 0) {
      return;
    }
    const firstNode =
      canvasNodes.find((node) => node.block.id === "start") ??
      [...canvasNodes].sort((a, b) => a.x - b.x || a.y - b.y)[0];
    void instance?.setCenter(
      firstNode.x + firstNode.width / 2,
      firstNode.y + firstNode.height / 2,
      {
        zoom: FIT_VIEW_MIN_ZOOM,
        duration: FIT_VIEW_DURATION_MS,
      },
    );
  }

  function updateZoom(viewport: Viewport) {
    setZoom((current) =>
      Math.round(current * ZOOM_PERCENT) ===
      Math.round(viewport.zoom * ZOOM_PERCENT)
        ? current
        : viewport.zoom,
    );
  }

  function updateDragPosition(blockId: string, position: DragPosition) {
    pendingDragPositionRef.current = { blockId, position };
    if (dragFrameRef.current !== null) {
      return;
    }
    dragFrameRef.current = window.requestAnimationFrame(() => {
      dragFrameRef.current = null;
      const pending = pendingDragPositionRef.current;
      if (!pending) {
        return;
      }
      setDragPositions((current) => {
        const existing = current[pending.blockId];
        if (
          existing &&
          existing.x === pending.position.x &&
          existing.y === pending.position.y
        ) {
          return current;
        }
        return {
          ...current,
          [pending.blockId]: pending.position,
        };
      });
    });
  }

  function commitDragPosition(blockId: string, position: DragPosition) {
    if (dragFrameRef.current !== null) {
      window.cancelAnimationFrame(dragFrameRef.current);
      dragFrameRef.current = null;
    }
    pendingDragPositionRef.current = null;
    const snapped = {
      x: snap(position.x),
      y: snap(position.y),
    };
    setDragPositions((current) => ({
      ...current,
      [blockId]: snapped,
    }));
    modelerProps?.onMoveBlock?.(blockId, snapped);
  }

  function draggedBlockKind(event: DragEvent) {
    const kind =
      event.dataTransfer.getData(MODELER_BLOCK_DRAG_MIME) ||
      event.dataTransfer.getData("text/plain") ||
      currentModelerBlockDrag() ||
      "";
    return isPaletteBlockKind(kind) ? kind : null;
  }

  function dropBlock(event: DragEvent) {
    if (!modelerProps || !instance || !modelerProps.onDropBlock) {
      return;
    }
    const kind = draggedBlockKind(event);
    if (!kind) {
      return;
    }
    event.preventDefault();
    const position = instance.screenToFlowPosition({
      x: event.clientX,
      y: event.clientY,
    });
    modelerProps.onDropBlock(kind, {
      x: snap(position.x),
      y: snap(position.y),
    });
    clearModelerBlockDrag();
  }

  function allowBlockDrop(event: DragEvent) {
    if (mode !== "modeler" || !draggedBlockKind(event)) {
      return;
    }
    event.preventDefault();
    event.dataTransfer.dropEffect = "copy";
  }

  function handleNodesChange(changes: NodeChange<WorkflowNode>[]) {
    if (mode !== "modeler") {
      return;
    }
    for (const change of nodeDragPositionChanges(changes)) {
      updateDragPosition(change.blockId, change.position);
    }
  }

  useEffect(() => {
    setDragPositions({});
  }, [baseCanvasNodes]);

  useEffect(
    () => () => {
      if (dragFrameRef.current !== null) {
        window.cancelAnimationFrame(dragFrameRef.current);
      }
    },
    [],
  );

  useEffect(() => {
    if (!instance || baseCanvasNodes.length === 0) {
      return;
    }
    void instance.fitView({
      padding: FIT_VIEW_PADDING,
      minZoom: FIT_VIEW_MIN_ZOOM,
      duration: FIT_VIEW_DURATION_MS,
    });
  }, [baseCanvasNodes.length, blockStructureKey, instance]);

  return (
    <section
      aria-label="Flow canvas"
      className={cn(
        "absolute overflow-hidden bg-background text-foreground",
        (props.framed ?? true)
          ? "inset-x-3 top-3 bottom-3 rounded-lg border border-border shadow-sm"
          : "inset-0",
      )}
    >
      {nodes.length === 0 ? (
        <div className="pointer-events-none absolute inset-0 z-10 grid place-items-center p-6">
          <div className="max-w-sm rounded-lg border bg-card/95 px-4 py-3 text-center text-card-foreground shadow-sm">
            <div className="text-sm font-medium">No workflow deployed</div>
            <div className="mt-1 text-xs text-muted-foreground">
              Start the runtime and deploy a workflow to populate the live token
              map.
            </div>
          </div>
        </div>
      ) : null}

      <ReactFlow<WorkflowNode, WorkflowEdge>
        nodes={nodes}
        edges={edges}
        nodeTypes={flowTypes.nodeTypes}
        edgeTypes={flowTypes.edgeTypes}
        minZoom={MIN_ZOOM}
        maxZoom={MAX_ZOOM}
        zoomOnPinch
        zoomOnScroll
        panOnScroll={false}
        nodesConnectable={mode === "modeler"}
        nodesDraggable={mode === "modeler"}
        elementsSelectable
        proOptions={{ hideAttribution: true }}
        onInit={setInstance}
        onNodesChange={handleNodesChange}
        onMove={
          mode === "readonly"
            ? (_, viewport) => updateZoom(viewport)
            : undefined
        }
        onNodeClick={(_, node) => props.onSelectBlock?.(node.id)}
        onEdgeClick={(_, edge) =>
          edge.data?.editable
            ? modelerProps?.onSelectEdge?.({
                edgeId: edge.id,
                from: edge.source,
                to: edge.target,
                annotation: edge.data.annotation ?? "",
              })
            : undefined
        }
        onNodeDragStart={() => {
          modelerProps?.onBeginBlockMove?.();
        }}
        onNodeDragStop={(_, node) => {
          commitDragPosition(node.id, node.position);
        }}
        onConnect={(connection: Connection) => {
          if (!connection.source || !connection.target) {
            return;
          }
          modelerProps?.onConnect?.({
            from: connection.source,
            to: connection.target,
          });
        }}
        onDragOver={allowBlockDrop}
        onDrop={dropBlock}
      >
        <Background
          gap={44}
          color="hsl(var(--border))"
          className="opacity-[0.42]"
        />
        {mode === "readonly" ? (
          <Controls showInteractive={false} position="bottom-right" />
        ) : null}
        {mode === "readonly" ? (
          <Panel
            position="top-left"
            className="flex items-center gap-2 rounded-lg border border-border bg-card/90 px-3 py-2 text-xs font-medium text-card-foreground shadow-lg backdrop-blur"
          >
            <span className="text-muted-foreground">
              {Math.round(zoom * ZOOM_PERCENT)}%
            </span>
            <Button
              type="button"
              size="sm"
              variant="secondary"
              className="h-7 px-2 text-xs"
              onClick={focusFlowStart}
            >
              Flow Start
            </Button>
          </Panel>
        ) : null}
      </ReactFlow>
    </section>
  );
}

function isPaletteBlockKind(kind: string): kind is PaletteBlockKind {
  return (
    kind === "service" ||
    kind === "task" ||
    kind === "wait" ||
    kind === "choose" ||
    kind === "fork" ||
    kind === "join" ||
    kind === "race" ||
    kind === "repeat" ||
    kind === "end"
  );
}

export function mergeNodeHandles(
  routedHandles: RoutedHandle[] | undefined,
  defaultHandles: RoutedHandle[],
) {
  return routedHandles?.length ? routedHandles : defaultHandles;
}

export function nodeDragPositionChanges(
  changes: Array<{
    id?: string;
    type: string;
    position?: DragPosition;
  }>,
) {
  return changes.flatMap((change) =>
    change.type === "position" && change.id && change.position
      ? [{ blockId: change.id, position: change.position }]
      : [],
  );
}

export function nodeHandles(
  nodeWidth: number,
  nodeHeight: number,
  corner: boolean,
  handles: Array<RoutedHandle & { type: "source" | "target" }>,
): NonNullable<WorkflowNode["handles"]> {
  return handles.map((handle) => ({
    id: handle.id,
    type: handle.type,
    position: handlePosition(handle.side),
    width: HANDLE_SIZE,
    height: HANDLE_SIZE,
    ...handleBounds(handle, nodeWidth, nodeHeight, corner),
  }));
}

function handleBounds(
  handle: RoutedHandle,
  nodeWidth: number,
  nodeHeight: number,
  corner: boolean,
) {
  if (corner) {
    switch (handle.side) {
      case "top":
        return { x: 0, y: -HANDLE_SIZE / 2 };
      case "right":
        return { x: nodeWidth - HANDLE_SIZE / 2, y: 0 };
      case "bottom":
        return { x: nodeWidth, y: nodeHeight - HANDLE_SIZE / 2 };
      case "left":
        return { x: -HANDLE_SIZE / 2, y: nodeHeight };
    }
  }
  switch (handle.side) {
    case "left":
      return {
        x: -HANDLE_SIZE / 2,
        y: nodeHeight / 2 + handle.offset - HANDLE_SIZE / 2,
      };
    case "right":
      return {
        x: nodeWidth - HANDLE_SIZE / 2,
        y: nodeHeight / 2 + handle.offset - HANDLE_SIZE / 2,
      };
    case "top":
      return {
        x: nodeWidth / 2 + handle.offset - HANDLE_SIZE / 2,
        y: -HANDLE_SIZE / 2,
      };
    case "bottom":
      return {
        x: nodeWidth / 2 + handle.offset - HANDLE_SIZE / 2,
        y: nodeHeight - HANDLE_SIZE / 2,
      };
  }
}

const WorkflowNodeComponent = memo(function WorkflowNodeComponent({
  data,
  selected,
}: NodeProps<WorkflowNode>) {
  const selectableReadonly = data.mode !== "modeler";
  return (
    <BaseNode
      aria-label={`${data.block.title} ${blockKindLabel(data.block.kind)} block with ${data.tokens.length} tokens`}
      className={cn(
        "group h-full w-full border text-left shadow-sm shadow-background/10 transition-[box-shadow,border-color,background-color,color]",
        "hover:border-primary/45 hover:shadow-md",
        blockShapeClass(data.block.kind),
        nodeTone(data.tokens),
        blockColor(data.block.color),
        selected && "border-primary shadow-lg shadow-primary/20",
        data.mode === "modeler" &&
          "cursor-move focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background focus-visible:outline-none",
        selectableReadonly &&
          "cursor-pointer focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background focus-visible:outline-none",
      )}
    >
      {data.targetHandles.map((handle) => (
        <WorkflowHandle
          key={handle.id}
          type="target"
          handle={handle}
          corner={isGatewayBlockKind(data.block.kind)}
        />
      ))}
      <BlockContent block={data.block} tokens={data.tokens} now={data.now} />
      {data.sourceHandles.map((handle) => (
        <WorkflowHandle
          key={handle.id}
          type="source"
          handle={handle}
          corner={isGatewayBlockKind(data.block.kind)}
        />
      ))}
    </BaseNode>
  );
});

function WorkflowHandle(props: {
  type: "source" | "target";
  handle: RoutedHandle;
  corner: boolean;
}) {
  const isSource = props.type === "source";
  return (
    <Handle
      id={props.handle.id}
      type={props.type}
      position={handlePosition(props.handle.side)}
      isConnectable
      style={handleStyle(props.handle, props.corner)}
      className={cn(
        "size-3 rounded-full border-2 opacity-85 shadow-sm transition-[opacity,transform] group-hover:scale-125 group-hover:opacity-100",
        isSource
          ? "border-background bg-foreground"
          : "border-foreground bg-background ring-2 ring-background",
      )}
    />
  );
}

function handlePosition(side: RoutedHandle["side"]) {
  switch (side) {
    case "left":
      return Position.Left;
    case "top":
      return Position.Top;
    case "bottom":
      return Position.Bottom;
    default:
      return Position.Right;
  }
}

function handleStyle(handle: RoutedHandle, corner: boolean): CSSProperties {
  if (corner) {
    switch (handle.side) {
      case "top":
        return { left: 0 };
      case "right":
        return { top: 0 };
      case "bottom":
        return { left: "100%" };
      case "left":
        return { top: "100%" };
    }
  }
  const offset = `calc(50% + ${handle.offset}px)`;
  if (handle.side === "left" || handle.side === "right") {
    return { top: offset };
  }
  return { left: offset };
}

function defaultSourceHandles(
  block: WorkflowBlock,
  mode: "readonly" | "modeler",
) {
  if (
    mode !== "modeler" ||
    block.kind === "finish" ||
    block.kind === "kill" ||
    block.kind === "end"
  ) {
    return [];
  }
  return [
    {
      id: `source-${block.id}`,
      side: "right" as const,
      offset: 0,
    },
  ];
}

function defaultTargetHandles(
  block: WorkflowBlock,
  mode: "readonly" | "modeler",
) {
  if (mode !== "modeler" || block.kind === "start") {
    return [];
  }
  return [
    {
      id: `target-${block.id}`,
      side: "left" as const,
      offset: 0,
    },
  ];
}

function WorkflowEdgeComponent({
  data,
  markerEnd,
  selected,
  sourceX,
  sourceY,
  targetX,
  targetY,
}: EdgeProps<WorkflowEdge>) {
  if (!data) {
    return null;
  }
  const active = Boolean(selected || data.hovered);
  return (
    <>
      <BaseEdge
        path={data.path}
        markerEnd={markerEnd}
        interactionWidth={24}
        style={{
          stroke: active ? "hsl(var(--primary))" : "hsl(var(--foreground))",
          strokeOpacity: active ? ACTIVE_EDGE_OPACITY : INACTIVE_EDGE_OPACITY,
          strokeWidth: active ? ACTIVE_EDGE_WIDTH : INACTIVE_EDGE_WIDTH,
        }}
      />
      <path
        d={data.path}
        fill="none"
        stroke="transparent"
        strokeLinecap="round"
        strokeWidth={24}
        className="react-flow__edge-interaction"
        onMouseEnter={() => data.onHoverChange?.(true)}
        onMouseLeave={() => data.onHoverChange?.(false)}
      />
      {data.default ? (
        <path
          d={
            data.defaultMarker
              ? defaultMarkerPathFromLayout(data.defaultMarker)
              : defaultMarkerPath(sourceX, sourceY, targetX, targetY)
          }
          fill="none"
          stroke={active ? "hsl(var(--primary))" : "hsl(var(--foreground))"}
          strokeLinecap="round"
          strokeOpacity={
            active
              ? ACTIVE_DEFAULT_MARKER_OPACITY
              : INACTIVE_DEFAULT_MARKER_OPACITY
          }
          strokeWidth={DEFAULT_MARKER_WIDTH}
        />
      ) : null}
      <EdgeLabels
        data={data}
        labelX={data.labelX}
        labelY={data.labelY}
        selected={active}
      />
    </>
  );
}

function EdgeLabels(props: {
  data: WorkflowEdgeData;
  labelX: number;
  labelY: number;
  selected: boolean;
}) {
  const routeLabel = props.data.loopRole
    ? `${routeRoleLabel(props.data.loopRole)} route`
    : props.data.default
      ? "Default route"
      : "Condition";
  return (
    <EdgeLabelRenderer>
      {props.data.label ? (
        <div
          className="nodrag nopan pointer-events-auto absolute rounded-md bg-background/90 px-1.5 py-0.5 text-[11px] font-medium text-foreground shadow-sm"
          onMouseEnter={() => props.data.onHoverChange?.(true)}
          onMouseLeave={() => props.data.onHoverChange?.(false)}
          style={{
            transform: `translate(-50%, -50%) translate(${props.labelX}px, ${props.labelY}px)`,
          }}
        >
          {props.data.label}
        </div>
      ) : null}
      {props.selected &&
      (props.data.condition || props.data.default || props.data.loopRole) ? (
        <div
          className="nodrag nopan pointer-events-none absolute z-50 max-w-72 rounded-md border border-primary/30 bg-card/95 px-3 py-2 text-xs leading-5 font-medium text-card-foreground shadow-lg ring-4 ring-primary/10"
          style={{
            transform: props.data.annotation
              ? `translate(${props.data.annotationX}px, ${
                  props.data.annotationY -
                  CONDITION_POPOVER_WITH_ANNOTATION_Y_OFFSET
                }px)`
              : `translate(${props.labelX - CONDITION_POPOVER_X_OFFSET}px, ${
                  props.labelY - CONDITION_POPOVER_Y_OFFSET
                }px)`,
          }}
        >
          <span className="text-muted-foreground">{routeLabel}</span>
          <div translate="no">
            {props.data.default ? "default" : props.data.condition}
          </div>
        </div>
      ) : null}
      {props.data.annotation ? (
        <div
          role={props.data.editable ? "button" : undefined}
          tabIndex={props.data.editable ? 0 : undefined}
          onClick={(event) => {
            if (!props.data.editable) {
              return;
            }
            event.stopPropagation();
            props.data.onSelect?.();
          }}
          onKeyDown={(event) => {
            if (!props.data.editable) {
              return;
            }
            if (event.key === "Enter" || event.key === " ") {
              event.preventDefault();
              event.stopPropagation();
              props.data.onSelect?.();
            }
          }}
          onMouseEnter={() => props.data.onHoverChange?.(true)}
          onMouseLeave={() => props.data.onHoverChange?.(false)}
          className={cn(
            "nodrag nopan absolute z-40 max-w-48 rounded-r-md border-l-4 bg-card/95 px-3 py-2 text-xs leading-5 text-muted-foreground shadow-md transition-[border-color,box-shadow,color]",
            props.data.editable
              ? "pointer-events-auto cursor-text focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
              : "pointer-events-auto",
            props.selected
              ? "border-primary text-card-foreground shadow-lg ring-4 ring-primary/10"
              : "border-muted-foreground/40",
          )}
          style={{
            transform: `translate(${props.data.annotationX}px, ${props.data.annotationY}px)`,
          }}
        >
          {props.data.annotation}
        </div>
      ) : null}
    </EdgeLabelRenderer>
  );
}

function routeRoleLabel(role: string) {
  switch (role) {
    case "again":
      return "Again";
    case "repeat":
      return "Repeat";
    case "exit":
      return "Exit";
    case "wait":
      return "Wait";
    case "time":
      return "Time";
    case "join":
      return "Join";
    default:
      return role;
  }
}

function stableFlowTypes(): FlowTypesRegistry {
  const registry =
    globalThis[FLOW_TYPES_REGISTRY] ??
    ({
      nodeTypes: {},
      edgeTypes: {},
    } satisfies FlowTypesRegistry);
  registry.nodeTypes.workflow = WorkflowNodeComponent;
  registry.edgeTypes.workflow = WorkflowEdgeComponent;
  globalThis[FLOW_TYPES_REGISTRY] = registry;
  return registry;
}

function defaultMarkerPath(
  sourceX: number,
  sourceY: number,
  targetX: number,
  targetY: number,
) {
  const dx = targetX - sourceX;
  const dy = targetY - sourceY;
  const length = Math.max(Math.hypot(dx, dy), 1);
  const unitX = dx / length;
  const unitY = dy / length;
  const centerX = sourceX + unitX * 34;
  const centerY = sourceY + unitY * 34;
  const slashHalf = 8;
  const perpX = -unitY * slashHalf;
  const perpY = unitX * slashHalf;
  return `M ${centerX - perpX} ${centerY - perpY} L ${centerX + perpX} ${centerY + perpY}`;
}

function defaultMarkerPathFromLayout(
  marker: NonNullable<WorkflowEdgeData["defaultMarker"]>,
) {
  return `M ${marker.x1} ${marker.y1} L ${marker.x2} ${marker.y2}`;
}

function BlockContent(props: {
  block: WorkflowBlock;
  tokens: FlowToken[];
  now?: string;
}) {
  if (isCompactBlockKind(props.block.kind)) {
    const waitingToken = props.tokens.find((token) => token.wakeUpAt);
    return (
      <div
        className={cn(
          "flex h-full w-full flex-col items-center justify-center gap-1 text-center",
          isGatewayBlockKind(props.block.kind) && "-rotate-45",
        )}
      >
        <div className="text-2xl leading-none font-semibold text-card-foreground">
          {blockMarker(props.block.kind)}
        </div>
        <div className="max-w-24 truncate text-[11px] font-semibold text-card-foreground">
          {props.block.title}
        </div>
        {props.block.kind === "timer" && props.block.duration ? (
          <div className="max-w-24 truncate text-[10px] font-medium text-muted-foreground tabular-nums">
            {waitingToken?.wakeUpAt
              ? formatCountdown(waitingToken.wakeUpAt, props.now)
              : props.block.duration}
          </div>
        ) : null}
        <div className="absolute top-1 right-1">
          <BlockTokenBadge tokens={props.tokens} />
        </div>
      </div>
    );
  }
  return (
    <>
      <BaseNodeHeader className="items-start px-4 pt-4 pb-0">
        <div className="min-w-0">
          <div className="text-[10px] font-semibold tracking-[0.24em] text-muted-foreground uppercase">
            {props.block.kind}
          </div>
          <BaseNodeHeaderTitle className="mt-1 truncate text-base font-semibold text-pretty text-card-foreground">
            {props.block.title}
          </BaseNodeHeaderTitle>
        </div>
        <BlockTokenBadge tokens={props.tokens} />
      </BaseNodeHeader>
      <BaseNodeContent className="p-4 pt-3">
        {props.block.description ? (
          <p className="line-clamp-2 text-xs leading-5 text-muted-foreground">
            {props.block.description}
          </p>
        ) : null}
        {props.block.topic ? (
          <div className="rounded-lg border border-border bg-muted/70 px-2.5 py-1.5 text-[11px] text-muted-foreground">
            {blockTopicLabel(props.block.kind)}:{" "}
            <span translate="no">{props.block.topic}</span>
          </div>
        ) : null}
        {props.block.backend ? (
          <div className="rounded-lg border border-border bg-muted/70 px-2.5 py-1.5 text-[11px] text-muted-foreground">
            backend: <span translate="no">{props.block.backend}</span>
          </div>
        ) : null}
        {props.block.duration ? (
          <div className="rounded-lg border border-border bg-muted/70 px-2.5 py-1.5 text-[11px] text-muted-foreground">
            timer: <span translate="no">{props.block.duration}</span>
          </div>
        ) : null}
        {props.block.retry ? (
          <div className="rounded-lg border border-border bg-muted/70 px-2.5 py-1.5 text-[11px] text-muted-foreground">
            retry:{" "}
            <span translate="no">
              {props.block.retry.maxAttempts} attempts
              {props.block.retry.backoff
                ? `, ${props.block.retry.backoff} backoff`
                : ""}
            </span>
          </div>
        ) : null}
      </BaseNodeContent>
    </>
  );
}

function groupTokensByBlock(tokens: FlowToken[]) {
  const grouped = new Map<string, FlowToken[]>();
  for (const token of tokens) {
    grouped.set(token.blockId, [...(grouped.get(token.blockId) ?? []), token]);
  }
  return grouped;
}

function nodeTone(tokens: FlowToken[]) {
  const hasActive = tokens.some((token) => token.tone === "active");
  const hasIncident = tokens.some((token) => token.tone === "incident");
  if (hasActive && hasIncident) {
    return "border-destructive/45 bg-card shadow-destructive/10 ring-2 ring-destructive/20 before:absolute before:inset-x-5 before:top-0 before:h-1 before:rounded-b-full before:bg-[linear-gradient(to_right,hsl(var(--primary))_0_50%,hsl(var(--destructive))_50%_100%)]";
  }
  if (hasIncident) {
    return "border-destructive/55 bg-card shadow-destructive/10 ring-2 ring-destructive/25 before:absolute before:inset-x-5 before:top-0 before:h-1 before:rounded-b-full before:bg-destructive";
  }
  if (hasActive) {
    return "border-primary/55 bg-card shadow-primary/10 ring-2 ring-primary/25 before:absolute before:inset-x-5 before:top-0 before:h-1 before:rounded-b-full before:bg-primary";
  }
  return "border-border bg-card/95 hover:border-muted-foreground/35";
}

function blockColor(color: WorkflowBlock["color"]) {
  switch (color ?? "white") {
    case "black":
      return "bg-zinc-950 text-zinc-50 [&_*]:text-zinc-50";
    case "blue":
      return "bg-blue-50 border-blue-200 dark:bg-blue-950/50 dark:border-blue-700/60";
    case "green":
      return "bg-emerald-50 border-emerald-200 dark:bg-emerald-950/50 dark:border-emerald-700/60";
    case "amber":
      return "bg-amber-50 border-amber-200 dark:bg-amber-950/50 dark:border-amber-700/60";
    case "purple":
      return "bg-purple-50 border-purple-200 dark:bg-purple-950/50 dark:border-purple-700/60";
    default:
      return "";
  }
}

function blockShapeClass(kind: string) {
  if (isGatewayBlockKind(kind)) {
    return "rotate-45 rounded-sm p-0";
  }
  if (kind === "start") {
    return "rounded-full p-0";
  }
  if (kind === "finish" || kind === "end") {
    return "rounded-full border-4 p-0";
  }
  if (kind === "kill") {
    return "rounded-full border-4 p-0";
  }
  if (kind === "timer") {
    return "rounded-full p-0";
  }
  return "rounded-md p-0";
}

function formatCountdown(wakeUpAt: string, now?: string) {
  const wake = new Date(wakeUpAt).getTime();
  const base = now ? new Date(now).getTime() : Date.now();
  if (Number.isNaN(wake) || Number.isNaN(base)) {
    return wakeUpAt;
  }
  const remaining = Math.max(0, wake - base);
  if (remaining === 0) {
    return "due";
  }
  const seconds = Math.ceil(remaining / 1000);
  if (seconds < 60) {
    return `${seconds}s left`;
  }
  const minutes = Math.floor(seconds / 60);
  const rest = seconds % 60;
  return `${minutes}m ${rest}s left`;
}

function BlockTokenBadge(props: { tokens: FlowToken[] }) {
  const activeCount = props.tokens.filter(
    (token) => token.tone === "active",
  ).length;
  const incidentCount = props.tokens.filter(
    (token) => token.tone === "incident",
  ).length;
  if (activeCount > 0 && incidentCount > 0) {
    return (
      <span
        className="inline-flex overflow-hidden rounded-full border border-border text-xs font-semibold shadow-sm"
        aria-label={`${activeCount} active and ${incidentCount} incident tokens`}
      >
        <span className="bg-primary px-2 py-0.5 text-primary-foreground">
          {activeCount}
        </span>
        <span className="bg-destructive px-2 py-0.5 text-destructive-foreground">
          {incidentCount}
        </span>
      </span>
    );
  }
  if (incidentCount > 0) {
    return <Badge variant="destructive">{incidentCount}</Badge>;
  }
  if (activeCount > 0) {
    return <Badge variant="default">{activeCount}</Badge>;
  }
  return null;
}
