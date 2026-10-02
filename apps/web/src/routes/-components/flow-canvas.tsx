import type {
  Edge,
  EdgeProps,
  EdgeTypes,
  Node,
  NodeProps,
  NodeTypes,
  ReactFlowInstance,
  Viewport,
} from "@xyflow/react";
import type { CSSProperties } from "react";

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
import { memo, useEffect, useMemo, useState } from "react";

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
import type { BlockStatus, ExecutionStatus, RequestStatus } from "./status";
import type { WorkflowBlock, WorkflowScope } from "./types";

import {
  blockKindLabel,
  blockMarker,
  blockTopicLabel,
  isCompactBlockKind,
  isGatewayBlockKind,
} from "./block-metadata";
import {
  layoutBlocks,
  routeEdges,
  withScopeInterruptEdges,
} from "./flow-layout";

export { withScopeInterruptEdges } from "./flow-layout";

const MIN_ZOOM = 0.25;
const MAX_ZOOM = 1.7;
const FLOW_START_ZOOM = 0.88;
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
  count?: number;
  requestId: string;
  executionId?: string;
  blockId: string;
  status: ExecutionStatus | BlockStatus | RequestStatus;
  tone: "active" | "incident";
  updatedAt: string;
  wakeUpAt?: string;
  attempts?: number;
};

type WorkflowNodeData = {
  block: WorkflowBlock;
  container?: boolean;
  sourceHandles: RoutedHandle[];
  targetHandles: RoutedHandle[];
  tokens: FlowToken[];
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
  onHoverChange?: (hovered: boolean) => void;
};

type WorkflowEdge = Edge<WorkflowEdgeData, "workflow">;
type FlowTypesRegistry = {
  nodeTypes: NodeTypes;
  edgeTypes: EdgeTypes;
};

type FlowCanvasSharedProps = {
  blocks: WorkflowBlock[];
  scopes?: WorkflowScope[];
  framed?: boolean;
};

export type RuntimeFlowCanvasProps = FlowCanvasSharedProps & {
  tokens?: FlowToken[];
  now?: string;
  onSelectBlock?: (blockId: string) => void;
};

declare global {
  var __orqflowWorkflowFlowTypes: FlowTypesRegistry | undefined;
}

export function FlowCanvas(props: RuntimeFlowCanvasProps) {
  return <RuntimeFlowCanvas {...props} />;
}

export function RuntimeFlowCanvas(props: RuntimeFlowCanvasProps) {
  return <FlowCanvasBase {...props} />;
}

function FlowCanvasBase(props: RuntimeFlowCanvasProps) {
  const [zoom, setZoom] = useState(1);
  const [instance, setInstance] = useState<ReactFlowInstance<
    WorkflowNode,
    WorkflowEdge
  > | null>(null);
  const flowTypes = stableFlowTypes();
  const [hoveredEdgeId, setHoveredEdgeId] = useState<string | null>(null);
  const graphBlocks = useMemo(
    () => withScopeInterruptEdges(props.blocks, props.scopes ?? []),
    [props.blocks, props.scopes],
  );
  const blockStructureKey = useMemo(
    () =>
      graphBlocks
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
    [graphBlocks],
  );
  const tokensByBlock = useMemo(
    () => groupTokensByBlock(props.tokens ?? []),
    [props.tokens],
  );
  const baseCanvasNodes = useMemo(
    () => layoutBlocks(graphBlocks),
    [graphBlocks],
  );
  const canvasNodes = baseCanvasNodes;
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
  const nodes = useMemo<WorkflowNode[]>(() => {
    const positions = new Map(canvasNodes.map((node) => [node.block.id, node]));
    const depth = (block: WorkflowBlock, seen = new Set<string>()): number => {
      if (!block.parentId || seen.has(block.id)) return 0;
      const parent = graphBlocks.find(
        (candidate) => candidate.id === block.parentId,
      );
      return parent ? 1 + depth(parent, new Set([...seen, block.id])) : 0;
    };
    return [...canvasNodes]
      .sort((a, b) => depth(a.block) - depth(b.block))
      .map(({ block, x, y, width, height }) => {
        const sourceHandles = handlesByNode.get(block.id)?.sourceHandles ?? [];
        const targetHandles =
          block.id === "start"
            ? []
            : (handlesByNode.get(block.id)?.targetHandles ?? []);
        return {
          id: block.id,
          type: "workflow",
          ...(block.parentId && positions.has(block.parentId)
            ? { parentId: block.parentId }
            : {}),
          position:
            block.parentId && positions.has(block.parentId)
              ? {
                  x: x - (positions.get(block.parentId)?.x ?? 0),
                  y: y - (positions.get(block.parentId)?.y ?? 0),
                }
              : { x, y },
          data: {
            block,
            container: canvasNodes.some(
              (node) => node.block.parentId === block.id,
            ),
            sourceHandles,
            targetHandles,
            tokens: tokensByBlock.get(block.id) ?? [],
            now: props.now,
          },
          draggable: false,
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
      });
  }, [canvasNodes, graphBlocks, handlesByNode, props.now, tokensByBlock]);
  const edges = useMemo<WorkflowEdge[]>(
    () =>
      routedEdges.map((edge) => {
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
            onHoverChange: (hovered) =>
              setHoveredEdgeId((current) =>
                hovered ? edge.id : current === edge.id ? null : current,
              ),
          },
          markerEnd: {
            type: MarkerType.ArrowClosed,
            color: "hsl(var(--foreground))",
            width: 16,
            height: 16,
          },
        };
      }),
    [hoveredEdgeId, routedEdges],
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
        zoom: FLOW_START_ZOOM,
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

  useEffect(() => {
    if (!instance || baseCanvasNodes.length === 0) {
      return;
    }
    void instance.fitView({
      padding: FIT_VIEW_PADDING,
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
        nodesConnectable={false}
        nodesDraggable={false}
        elementsSelectable
        proOptions={{ hideAttribution: true }}
        onInit={setInstance}
        onMove={(_, viewport) => updateZoom(viewport)}
        onNodeClick={(_, node) => props.onSelectBlock?.(node.id)}
      >
        <Background
          gap={44}
          color="hsl(var(--border))"
          className="opacity-[0.42]"
        />
        <Controls showInteractive={false} position="bottom-right" />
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
      </ReactFlow>
    </section>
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
  return (
    <BaseNode
      aria-label={`${data.block.title} ${blockKindLabel(data.block.kind)} block with ${data.tokens.length} tokens`}
      className={cn(
        "group h-full w-full border text-left transition-[box-shadow,border-color,background-color,color]",
        data.container
          ? "rounded-lg border-dashed border-muted-foreground/45 bg-muted/25 shadow-none"
          : "shadow-sm shadow-background/10 hover:border-primary/45 hover:shadow-md",
        !data.container && blockShapeClass(data.block.kind),
        nodeTone(data.tokens),
        !data.container && blockColor(data.block.color),
        selected && "border-primary shadow-lg shadow-primary/20",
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
      {data.container ? (
        <div className="pointer-events-none absolute top-1 left-3 z-10 max-w-[calc(100%-3rem)] truncate rounded bg-background/85 px-1.5 py-0.5 text-[10px] font-semibold tracking-wide text-muted-foreground uppercase">
          {data.block.title} · subprocess
        </div>
      ) : (
        <BlockContent block={data.block} tokens={data.tokens} now={data.now} />
      )}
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
      isConnectable={false}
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
          onMouseEnter={() => props.data.onHoverChange?.(true)}
          onMouseLeave={() => props.data.onHoverChange?.(false)}
          className={cn(
            "nodrag nopan pointer-events-auto absolute z-40 max-w-48 rounded-r-md border-l-4 bg-card/95 px-3 py-2 text-xs leading-5 text-muted-foreground shadow-md transition-[border-color,box-shadow,color]",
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
  if (props.block.position && props.block.sourceKind) {
    return (
      <div
        className={cn(
          "flex h-full w-full flex-col items-center justify-center gap-1 overflow-hidden px-2 text-center",
          isGatewayBlockKind(props.block.kind) && "-rotate-45",
        )}
      >
        <span className="text-[9px] font-medium tracking-wide text-muted-foreground uppercase">
          {blockKindLabel(props.block.kind)}
        </span>
        <span
          title={props.block.title}
          className="line-clamp-2 max-w-full text-[11px] leading-tight font-semibold text-pretty break-words text-card-foreground"
        >
          {props.block.title}
        </span>
        <BlockTokenBadge tokens={props.tokens} />
      </div>
    );
  }
  if (isCompactBlockKind(props.block.kind)) {
    const waitingToken = props.tokens.find((token) => token.wakeUpAt);
    const marker = blockMarker(props.block.kind);
    return (
      <div
        className={cn(
          "flex h-full w-full flex-col items-center justify-center gap-1 text-center",
          isGatewayBlockKind(props.block.kind) && "-rotate-45",
        )}
      >
        {marker ? (
          <div className="text-2xl leading-none font-semibold text-card-foreground">
            {marker}
          </div>
        ) : null}
        <div className="max-w-24 text-[11px] leading-tight font-semibold text-pretty break-words text-card-foreground">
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
          <BaseNodeHeaderTitle className="mt-1 line-clamp-2 text-base font-semibold text-pretty break-words text-card-foreground">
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
  const activeCount = props.tokens
    .filter((token) => token.tone === "active")
    .reduce((total, token) => total + (token.count ?? 1), 0);
  const incidentCount = props.tokens
    .filter((token) => token.tone === "incident")
    .reduce((total, token) => total + (token.count ?? 1), 0);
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
