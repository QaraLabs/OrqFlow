import { useRef, useState } from "react";

import { Badge } from "@/components/ui/badge";
import { cn } from "@/lib/utils";
import { layoutBlocks, routeEdges, snap } from "./flow-layout";
import type { WorkflowBlock } from "./types";

const INITIAL_PAN = { x: 90, y: 95 };
const INITIAL_ZOOM = 1;
const MIN_ZOOM = 0.45;
const MAX_ZOOM = 1.7;
const WHEEL_ZOOM_FACTOR = 0.001;
const ZOOM_PRECISION = 2;
const ZOOM_PERCENT = 100;
const PRIMARY_MOUSE_BUTTON = 0;
const CANVAS_WIDTH = 4200;
const CANVAS_HEIGHT = 1120;
const ARROW_MARKER_SIZE = 10;
const ARROW_MARKER_REF_X = 8;
const ARROW_MARKER_REF_Y = 3;
const ARROW_PATH = "M 0 0 L 8 3 L 0 6 z";
const ARROW_OPACITY = 0.9;
const ACTIVE_EDGE_OPACITY = 0.95;
const INACTIVE_EDGE_OPACITY = 0.68;
const ACTIVE_EDGE_WIDTH = 4.5;
const INACTIVE_EDGE_WIDTH = 3.25;
const ACTIVE_DEFAULT_MARKER_OPACITY = 0.9;
const INACTIVE_DEFAULT_MARKER_OPACITY = 0.62;
const DEFAULT_MARKER_WIDTH = 2.5;
const CONDITION_POPOVER_X_OFFSET = 96;
const CONDITION_POPOVER_Y_OFFSET = 52;
const CENTER_VIEWPORT_PADDING = 180;

export type FlowToken = {
  requestId: string;
  blockId: string;
  status: string;
  tone: "active" | "incident";
  updatedAt: string;
  wakeUpAt?: string;
  attempts?: number;
};

export function FlowCanvas(props: {
  blocks: WorkflowBlock[];
  tokens?: FlowToken[];
  mode?: "readonly" | "modeler";
  now?: string;
  onSelectBlock?: (blockId: string) => void;
  onMoveBlock?: (blockId: string, position: { x: number; y: number }) => void;
}) {
  const viewportRef = useRef<HTMLElement | null>(null);
  const [pan, setPan] = useState(INITIAL_PAN);
  const [zoom, setZoom] = useState(INITIAL_ZOOM);
  const [hoveredEdge, setHoveredEdge] = useState<string | null>(null);
  const [selectedEdge, setSelectedEdge] = useState<string | null>(null);
  const [dragStart, setDragStart] = useState<{ x: number; y: number } | null>(
    null,
  );
  const [nodeDrag, setNodeDrag] = useState<{
    blockId: string;
    offsetX: number;
    offsetY: number;
  } | null>(null);
  const nodes = layoutBlocks(props.blocks);
  const edges = routeEdges(nodes);
  const tokensByBlock = groupTokensByBlock(props.tokens ?? []);

  function centerFlow() {
    const viewport = viewportRef.current;
    if (!viewport || nodes.length === 0) {
      setPan(INITIAL_PAN);
      setZoom(INITIAL_ZOOM);
      return;
    }

    const bounds = nodes.reduce(
      (current, node) => ({
        minX: Math.min(current.minX, node.x),
        minY: Math.min(current.minY, node.y),
        maxX: Math.max(current.maxX, node.x + node.width),
        maxY: Math.max(current.maxY, node.y + node.height),
      }),
      {
        minX: Number.POSITIVE_INFINITY,
        minY: Number.POSITIVE_INFINITY,
        maxX: Number.NEGATIVE_INFINITY,
        maxY: Number.NEGATIVE_INFINITY,
      },
    );
    const flowWidth = bounds.maxX - bounds.minX;
    const flowHeight = bounds.maxY - bounds.minY;
    const usableWidth = Math.max(
      viewport.clientWidth - CENTER_VIEWPORT_PADDING,
      flowWidth,
    );
    const usableHeight = Math.max(
      viewport.clientHeight - CENTER_VIEWPORT_PADDING,
      flowHeight,
    );
    const fitZoom = Math.min(
      usableWidth / flowWidth,
      usableHeight / flowHeight,
    );
    const nextZoom = Number(
      Math.min(MAX_ZOOM, Math.max(MIN_ZOOM, fitZoom)).toFixed(ZOOM_PRECISION),
    );
    const centerX = bounds.minX + flowWidth / 2;
    const centerY = bounds.minY + flowHeight / 2;
    setZoom(nextZoom);
    setPan({
      x: Math.round(viewport.clientWidth / 2 - centerX * nextZoom),
      y: Math.round(viewport.clientHeight / 2 - centerY * nextZoom),
    });
  }

  return (
    <section
      ref={viewportRef}
      aria-label="Flow canvas"
      className="absolute inset-x-3 bottom-3 top-3 cursor-grab overflow-hidden rounded-lg border border-border bg-background text-foreground shadow-sm active:cursor-grabbing"
      onMouseDown={(event) => {
        if (event.button === PRIMARY_MOUSE_BUTTON && !nodeDrag) {
          setSelectedEdge(null);
          setDragStart({ x: event.clientX - pan.x, y: event.clientY - pan.y });
        }
      }}
      onMouseLeave={() => {
        setDragStart(null);
        setNodeDrag(null);
      }}
      onMouseUp={() => {
        setDragStart(null);
        setNodeDrag(null);
      }}
      onMouseMove={(event) => {
        if (nodeDrag) {
          props.onMoveBlock?.(nodeDrag.blockId, {
            x: snap((event.clientX - pan.x) / zoom - nodeDrag.offsetX),
            y: snap((event.clientY - pan.y) / zoom - nodeDrag.offsetY),
          });
        } else if (dragStart) {
          setPan({
            x: event.clientX - dragStart.x,
            y: event.clientY - dragStart.y,
          });
        }
      }}
      onWheel={(event) => {
        const next = Math.min(
          MAX_ZOOM,
          Math.max(MIN_ZOOM, zoom - event.deltaY * WHEEL_ZOOM_FACTOR),
        );
        setZoom(Number(next.toFixed(ZOOM_PRECISION)));
      }}
    >
      <div className="pointer-events-none absolute inset-0 opacity-[0.32] [background-image:linear-gradient(hsl(var(--border))_1px,transparent_1px),linear-gradient(90deg,hsl(var(--border))_1px,transparent_1px)] [background-size:44px_44px]" />

      <div className="absolute right-5 top-5 z-10 flex items-center gap-2 rounded-lg border border-border bg-card/90 px-3 py-2 text-xs font-medium text-card-foreground shadow-lg backdrop-blur">
        <span className="h-2.5 w-2.5 rounded-full bg-primary shadow-[0_0_0_4px_hsl(var(--primary)/0.14)]" />
        <span>
          {props.mode === "modeler" ? "Layout Modeler" : "Live Token Map"}
        </span>
        <span className="text-muted-foreground">
          {Math.round(zoom * ZOOM_PERCENT)}%
        </span>
        <button
          type="button"
          className="rounded-md border border-border bg-background px-2 py-1 text-xs font-medium text-foreground transition-colors hover:bg-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
          onClick={(event) => {
            event.stopPropagation();
            centerFlow();
          }}
          onMouseDown={(event) => event.stopPropagation()}
        >
          Center Flow
        </button>
      </div>

      <div
        className="absolute left-0 top-0 origin-top-left"
        style={{
          width: CANVAS_WIDTH,
          height: CANVAS_HEIGHT,
          transform: `translate(${pan.x}px, ${pan.y}px) scale(${zoom})`,
        }}
      >
        <svg
          className="absolute inset-0 h-full w-full overflow-visible"
          aria-hidden="true"
        >
          <defs>
            <marker
              id="flow-arrow"
              markerHeight={ARROW_MARKER_SIZE}
              markerWidth={ARROW_MARKER_SIZE}
              orient="auto"
              refX={ARROW_MARKER_REF_X}
              refY={ARROW_MARKER_REF_Y}
            >
              <path
                d={ARROW_PATH}
                fill="hsl(var(--muted-foreground))"
                opacity={ARROW_OPACITY}
              />
            </marker>
          </defs>
          {edges.map((edge) => {
            const active = hoveredEdge === edge.id || selectedEdge === edge.id;
            return (
              <g key={edge.id}>
                <path
                  d={edge.path}
                  fill="none"
                  stroke="hsl(var(--muted-foreground))"
                  strokeOpacity={
                    active ? ACTIVE_EDGE_OPACITY : INACTIVE_EDGE_OPACITY
                  }
                  strokeWidth={active ? ACTIVE_EDGE_WIDTH : INACTIVE_EDGE_WIDTH}
                  markerEnd="url(#flow-arrow)"
                  className="pointer-events-auto transition-[stroke-width,stroke-opacity]"
                  onClick={(event) => {
                    event.stopPropagation();
                    setSelectedEdge((current) =>
                      current === edge.id ? null : edge.id,
                    );
                  }}
                  onMouseDown={(event) => event.stopPropagation()}
                  onMouseEnter={() => setHoveredEdge(edge.id)}
                  onMouseLeave={() => setHoveredEdge(null)}
                />
                {edge.defaultMarker ? (
                  <line
                    x1={edge.defaultMarker.x1}
                    y1={edge.defaultMarker.y1}
                    x2={edge.defaultMarker.x2}
                    y2={edge.defaultMarker.y2}
                    stroke="hsl(var(--foreground))"
                    strokeOpacity={
                      active
                        ? ACTIVE_DEFAULT_MARKER_OPACITY
                        : INACTIVE_DEFAULT_MARKER_OPACITY
                    }
                    strokeWidth={DEFAULT_MARKER_WIDTH}
                    strokeLinecap="round"
                  />
                ) : null}
                {edge.label ? (
                  <text
                    x={edge.labelX}
                    y={edge.labelY}
                    className="fill-muted-foreground text-[11px] font-medium"
                    textAnchor="middle"
                  >
                    {edge.label}
                  </text>
                ) : null}
              </g>
            );
          })}
        </svg>
        {edges
          .filter(
            (edge) =>
              selectedEdge === edge.id &&
              (edge.condition || edge.default || edge.loopRole),
          )
          .map((edge) => (
            <div
              key={`${edge.id}:condition`}
              className="pointer-events-none absolute max-w-72 rounded-xl border border-primary/30 bg-card/95 px-3 py-2 text-xs font-medium leading-5 text-card-foreground shadow-lg ring-4 ring-primary/10"
              style={{
                left: edge.labelX - CONDITION_POPOVER_X_OFFSET,
                top: edge.labelY - CONDITION_POPOVER_Y_OFFSET,
              }}
            >
              <span className="text-muted-foreground">
                {edge.loopRole
                  ? `${edge.loopRole === "repeat" ? "Repeat" : "Exit"} route`
                  : edge.default
                    ? "Default route"
                    : "Condition"}
              </span>
              <div translate="no">
                {edge.default ? "default" : edge.condition}
              </div>
            </div>
          ))}
        {edges
          .filter((edge) => edge.annotation)
          .map((edge) => {
            const active = hoveredEdge === edge.id || selectedEdge === edge.id;
            return (
              <div
                key={`${edge.id}:annotation`}
                className={cn(
                  "pointer-events-auto absolute max-w-48 rounded-r-xl border-l-4 bg-card/95 px-3 py-2 text-xs leading-5 text-muted-foreground shadow-md transition-[border-color,box-shadow,color]",
                  active
                    ? "border-primary text-card-foreground shadow-lg ring-4 ring-primary/10"
                    : "border-muted-foreground/40",
                )}
                style={{ left: edge.annotationX, top: edge.annotationY }}
                onClick={(event) => {
                  event.stopPropagation();
                  setSelectedEdge((current) =>
                    current === edge.id ? null : edge.id,
                  );
                }}
                onMouseDown={(event) => event.stopPropagation()}
                onMouseEnter={() => setHoveredEdge(edge.id)}
                onMouseLeave={() => setHoveredEdge(null)}
              >
                {edge.annotation}
              </div>
            );
          })}
        {nodes.map(({ block, x, y, width, height }) => {
          const blockTokens = tokensByBlock.get(block.id) ?? [];
          const selectableReadonly = props.mode !== "modeler";
          const selectableModeler = props.mode === "modeler";
          const selectable = selectableReadonly || selectableModeler;
          const edgeActive = edges.some(
            (edge) =>
              (edge.id === hoveredEdge || edge.id === selectedEdge) &&
              (edge.from === block.id || edge.to === block.id),
          );
          return (
            <div
              key={block.id}
              aria-label={`${block.title} ${block.kind} block with ${blockTokens.length} tokens`}
              className={cn(
                "group absolute border text-left shadow-sm shadow-background/10 transition-[box-shadow,border-color,background-color,color]",
                blockShapeClass(block.kind),
                nodeTone(blockTokens),
                blockColor(block.color),
                edgeActive && "border-primary shadow-primary/20",
                props.mode === "modeler" &&
                  "cursor-move hover:shadow-lg focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background",
                selectableReadonly &&
                  "cursor-pointer hover:shadow-lg focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background",
              )}
              role={selectable ? "button" : undefined}
              tabIndex={selectable ? 0 : undefined}
              style={{ left: x, top: y, width, height }}
              onMouseDown={(event) => {
                if (
                  props.mode === "modeler" &&
                  event.button === PRIMARY_MOUSE_BUTTON
                ) {
                  event.stopPropagation();
                  setNodeDrag({
                    blockId: block.id,
                    offsetX: (event.clientX - pan.x) / zoom - x,
                    offsetY: (event.clientY - pan.y) / zoom - y,
                  });
                } else if (selectableReadonly) {
                  event.stopPropagation();
                }
              }}
              onClick={(event) => {
                if (!selectable) {
                  return;
                }
                event.stopPropagation();
                props.onSelectBlock?.(block.id);
              }}
              onKeyDown={(event) => {
                if (!selectable) {
                  return;
                }
                if (event.key === "Enter" || event.key === " ") {
                  event.preventDefault();
                  props.onSelectBlock?.(block.id);
                }
              }}
            >
              <BlockContent
                block={block}
                tokens={blockTokens}
                now={props.now}
              />
            </div>
          );
        })}
      </div>
    </section>
  );
}

function BlockContent(props: {
  block: WorkflowBlock;
  tokens: FlowToken[];
  now?: string;
}) {
  if (isCompactShape(props.block.kind)) {
    const waitingToken = props.tokens.find((token) => token.wakeUpAt);
    return (
      <div
        className={cn(
          "flex h-full w-full flex-col items-center justify-center gap-1 text-center",
          isGateway(props.block.kind) && "-rotate-45",
        )}
      >
        <div className="text-2xl font-semibold leading-none text-card-foreground">
          {blockMarker(props.block.kind)}
        </div>
        <div className="max-w-24 truncate text-[11px] font-semibold text-card-foreground">
          {props.block.title}
        </div>
        {props.block.kind === "timer" && props.block.duration ? (
          <div className="max-w-24 truncate text-[10px] font-medium tabular-nums text-muted-foreground">
            {waitingToken?.wakeUpAt
              ? formatCountdown(waitingToken.wakeUpAt, props.now)
              : props.block.duration}
          </div>
        ) : null}
        <div className="absolute right-1 top-1">
          <BlockTokenBadge tokens={props.tokens} />
        </div>
      </div>
    );
  }
  return (
    <div className="p-4">
      <div className="flex items-start justify-between gap-3">
        <div className="min-w-0">
          <div className="text-[10px] font-semibold uppercase tracking-[0.24em] text-muted-foreground">
            {props.block.kind}
          </div>
          <div className="mt-1 truncate text-base font-semibold text-card-foreground text-pretty">
            {props.block.title}
          </div>
        </div>
        <BlockTokenBadge tokens={props.tokens} />
      </div>
      {props.block.description ? (
        <p className="mt-3 line-clamp-2 text-xs leading-5 text-muted-foreground">
          {props.block.description}
        </p>
      ) : null}
      {props.block.topic ? (
        <div className="mt-3 rounded-lg border border-border bg-muted/70 px-2.5 py-1.5 text-[11px] text-muted-foreground">
          {topicLabel(props.block)}:{" "}
          <span translate="no">{props.block.topic}</span>
        </div>
      ) : null}
      {props.block.duration ? (
        <div className="mt-3 rounded-lg border border-border bg-muted/70 px-2.5 py-1.5 text-[11px] text-muted-foreground">
          timer: <span translate="no">{props.block.duration}</span>
        </div>
      ) : null}
      {props.block.retry ? (
        <div className="mt-3 rounded-lg border border-border bg-muted/70 px-2.5 py-1.5 text-[11px] text-muted-foreground">
          retry:{" "}
          <span translate="no">
            {props.block.retry.maxAttempts} attempts
            {props.block.retry.backoff
              ? `, ${props.block.retry.backoff} backoff`
              : ""}
          </span>
        </div>
      ) : null}
    </div>
  );
}

function topicLabel(block: WorkflowBlock) {
  return block.kind === "receive" ? "message" : "topic";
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
  if (isGateway(kind)) {
    return "rotate-45 rounded-md p-0";
  }
  if (kind === "start") {
    return "rounded-full p-0";
  }
  if (kind === "finish") {
    return "rounded-full border-4 p-0";
  }
  if (kind === "kill") {
    return "rounded-full border-4 p-0";
  }
  if (kind === "timer") {
    return "rounded-full p-0";
  }
  return "rounded-2xl p-0";
}

function blockMarker(kind: string) {
  switch (kind) {
    case "exclusive_gateway":
      return "X";
    case "loop_gateway":
      return "LOOP";
    case "parallel_gateway":
      return "+";
    case "inclusive_gateway":
      return "O";
    case "finish":
      return "END";
    case "kill":
      return "X";
    case "timer":
      return "T";
    default:
      return "";
  }
}

function isCompactShape(kind: string) {
  return (
    isGateway(kind) ||
    kind === "start" ||
    kind === "finish" ||
    kind === "kill" ||
    kind === "timer"
  );
}

function isGateway(kind: string) {
  return (
    kind === "exclusive_gateway" ||
    kind === "loop_gateway" ||
    kind === "parallel_gateway" ||
    kind === "inclusive_gateway"
  );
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
