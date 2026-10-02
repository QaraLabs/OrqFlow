import type { WorkflowBlock, WorkflowScope } from "./types";

import { isEventBlockKind, isGatewayBlockKind } from "./block-metadata";

export type CanvasNode = {
  block: WorkflowBlock;
  x: number;
  y: number;
  width: number;
  height: number;
};

export type RoutedEdge = {
  id: string;
  from: string;
  to: string;
  sourceHandle: RoutedHandle;
  targetHandle: RoutedHandle;
  path: string;
  label?: string;
  condition?: string;
  default?: boolean;
  annotation?: string;
  loopRole?: string;
  delay?: string;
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
};

export type RoutedHandle = {
  id: string;
  side: PortSide;
  offset: number;
};

// DSL scope blocks represent the interruption's affected region. BPMN scopes
// carry activityId, so their boundary event is attached only to that activity;
// its normal outgoing flows already render the handler path.
export function withScopeInterruptEdges(
  blocks: WorkflowBlock[],
  scopes: WorkflowScope[],
) {
  const blockIDs = new Set(blocks.map((block) => block.id));
  const extraEdges = new Map<string, NonNullable<WorkflowBlock["outgoing"]>>();
  for (const scope of scopes) {
    if (scope.activityId) {
      continue;
    }
    for (const source of scope.blocks) {
      if (!blockIDs.has(source)) {
        continue;
      }
      for (const interrupt of scope.interrupts) {
        if (!blockIDs.has(interrupt.target)) {
          continue;
        }
        const label = interrupt.duration
          ? `after ${interrupt.duration}`
          : interrupt.condition
            ? `when ${interrupt.condition}`
            : "interrupt";
        extraEdges.set(source, [
          ...(extraEdges.get(source) ?? []),
          {
            id: `scope:${scope.id}:${source}:${interrupt.id}`,
            from: source,
            to: interrupt.target,
            label,
          },
        ]);
      }
    }
  }
  return blocks.map((block) => {
    const edges = extraEdges.get(block.id);
    return edges
      ? { ...block, outgoing: [...(block.outgoing ?? []), ...edges] }
      : block;
  });
}

const CARD_WIDTH = 256;
const CARD_HEIGHT = 210;
const CARD_EXTRA_DETAIL_ROW_HEIGHT = 38;
const CARD_BASE_DETAIL_ROWS = 3;
const EVENT_WIDTH = 128;
const EVENT_HEIGHT = 72;
const GATEWAY_SIZE = 88;
const X_GAP = 460;
const Y_GAP = 300;
const MIN_EDGE_GAP = 132;
const MIN_TEXT_EDGE_GAP = 420;
const NODE_PADDING = 38;
const PORT_STUB = 36;
const AUTO_LAYOUT_ORIGIN = { x: 130, y: 132 };
const HALF = 2;
const LAYER_INCREMENT = 1;
const COUNT_INCREMENT = 1;
const LABEL_Y_OFFSET = 10;
const LABEL_BOX_MIN_WIDTH = 48;
const LABEL_BOX_MAX_WIDTH = 320;
const LABEL_BOX_HORIZONTAL_PADDING = 16;
const LABEL_BOX_CHAR_WIDTH = 7;
const LABEL_BOX_HEIGHT = 22;
const LABEL_NODE_GAP = 12;
const ANNOTATION_FROM_SOURCE_X = 76;
const ANNOTATION_FROM_MID_X = 48;
const ANNOTATION_TARGET_PADDING = 260;
const LOOP_BACK_LANE_GAP = 72;
const LOOP_BACK_LABEL_OFFSET = 10;
const LOOP_BACK_ANNOTATION_WIDTH = 192;
const LOOP_BACK_ANNOTATION_X_PADDING = 24;
const LOOP_BACK_ANNOTATION_Y_OFFSET = 12;
const GATEWAY_ANNOTATION_LANE_OFFSET = 48;
const ANNOTATION_Y_OFFSET = 24;
const ANNOTATION_STACK_GAP = 96;
const ANNOTATION_BOX_WIDTH = 192;
const ANNOTATION_BOX_HEIGHT = 72;
const ANNOTATION_COLLISION_GAP = 16;
const OUTGOING_PORT_GAP = 20;
const INCOMING_PORT_GAP = 14;
const DEFAULT_MARKER_DISTANCE = 28;
const DEFAULT_MARKER_SLASH_X = 10;
const DEFAULT_MARKER_SLASH_Y = 13;
const SNAP_GRID_SIZE = 22;
const STRAIGHT_EDGE_TOLERANCE = 3;
const ROTATED_CORNER_OFFSET = Math.round(
  (GATEWAY_SIZE * (Math.SQRT2 - 1)) / HALF,
);

export function layoutBlocks(blocks: WorkflowBlock[]): CanvasNode[] {
  if (blocks.some((block) => block.position)) {
    const auto = autoLayout(blocks);
    return blocks.map((block) => {
      const fallback = nodeSize(block);
      const position = auto.get(block.id) ?? AUTO_LAYOUT_ORIGIN;
      return {
        block,
        x: block.position?.x ?? block.layout?.x ?? position.x,
        y: block.position?.y ?? block.layout?.y ?? position.y,
        width: block.position?.width ?? fallback.width,
        height: block.position?.height ?? fallback.height,
      };
    });
  }
  const auto = autoLayout(blocks);
  const nodes = blocks.map((block) => {
    const fallback = auto.get(block.id) ?? AUTO_LAYOUT_ORIGIN;
    return {
      block,
      x: block.layout?.x ?? fallback.x,
      y: block.layout?.y ?? fallback.y,
      ...nodeSize(block),
    };
  });
  applyHorizontalTextSpacing(nodes);
  avoidNodeOverlaps(nodes);
  applyBranchSubtreeSpacing(nodes);
  avoidNodeOverlaps(nodes);
  return nodes;
}

export function nodeSize(blockOrKind: WorkflowBlock | string) {
  if (typeof blockOrKind !== "string" && blockOrKind.position) {
    return {
      width: blockOrKind.position.width,
      height: blockOrKind.position.height,
    };
  }
  const kind = typeof blockOrKind === "string" ? blockOrKind : blockOrKind.kind;
  if (isGateway(kind)) {
    return { width: GATEWAY_SIZE, height: GATEWAY_SIZE };
  }
  if (isEvent(kind)) {
    return { width: EVENT_WIDTH, height: EVENT_HEIGHT };
  }
  return {
    width: CARD_WIDTH,
    height:
      CARD_HEIGHT +
      Math.max(0, detailRowCount(blockOrKind) - CARD_BASE_DETAIL_ROWS) *
        CARD_EXTRA_DETAIL_ROW_HEIGHT,
  };
}

export function autoLayout(blocks: WorkflowBlock[]) {
  const positions = new Map<string, { x: number; y: number }>();
  if (blocks.length === 0) {
    return positions;
  }
  const byId = new Map(blocks.map((block) => [block.id, block]));
  const originalIndex = new Map(
    blocks.map((block, index) => [block.id, index] as const),
  );
  const layerById = new Map<string, number>();
  const orderById = new Map<string, number>();
  const start = blocks.find((block) => block.id === "start") ?? blocks[0];
  assignAutoLayoutLayers(start, byId, layerById, 0, new Set([start.id]));
  orderById.set(start.id, 0);
  const lastConnectedLayer = Math.max(...layerById.values());
  for (const block of blocks) {
    if (!layerById.has(block.id)) {
      layerById.set(block.id, lastConnectedLayer);
    }
  }
  const incomingById = buildIncomingEdges(blocks, layerById, byId);
  const layers = new Map<number, WorkflowBlock[]>();
  for (const block of blocks) {
    const layer = layerById.get(block.id) ?? 0;
    layers.set(layer, [...(layers.get(layer) ?? []), block]);
  }
  const sortedLayers = [...layers.entries()].sort((a, b) => a[0] - b[0]);
  for (const [layer, items] of sortedLayers) {
    const orderedItems =
      layer === 0
        ? items
        : [...items].sort((left, right) => {
            const leftScore = autoLayoutOrderScore(
              left,
              incomingById,
              orderById,
              originalIndex,
            );
            const rightScore = autoLayoutOrderScore(
              right,
              incomingById,
              orderById,
              originalIndex,
            );
            return (
              leftScore - rightScore ||
              (originalIndex.get(left.id) ?? 0) -
                (originalIndex.get(right.id) ?? 0)
            );
          });
    const offset = ((items.length - COUNT_INCREMENT) * Y_GAP) / HALF;
    orderedItems.forEach((block, index) => {
      orderById.set(block.id, index);
      positions.set(block.id, {
        x: AUTO_LAYOUT_ORIGIN.x + layer * X_GAP,
        y: AUTO_LAYOUT_ORIGIN.y + index * Y_GAP - offset,
      });
    });
  }
  return positions;
}

function assignAutoLayoutLayers(
  block: WorkflowBlock,
  byId: Map<string, WorkflowBlock>,
  layerById: Map<string, number>,
  layer: number,
  path: Set<string>,
) {
  const current = layerById.get(block.id);
  if (current === undefined || layer > current) {
    layerById.set(block.id, layer);
  }

  for (const outgoing of block.outgoing ?? []) {
    const next = byId.get(outgoing.to);
    if (!next || path.has(next.id) || isRepeatBackRole(outgoing.loopRole)) {
      continue;
    }
    assignAutoLayoutLayers(
      next,
      byId,
      layerById,
      layer + LAYER_INCREMENT,
      new Set([...path, next.id]),
    );
  }
}

function buildIncomingEdges(
  blocks: WorkflowBlock[],
  layerById: Map<string, number>,
  byId: Map<string, WorkflowBlock>,
) {
  const incomingById = new Map<
    string,
    { from: string; fromLayer: number; outgoingIndex: number; total: number }[]
  >();
  for (const block of blocks) {
    const fromLayer = layerById.get(block.id) ?? 0;
    const outgoing = block.outgoing ?? [];
    outgoing.forEach((edge, outgoingIndex) => {
      const target = byId.get(edge.to);
      if (!target) {
        return;
      }
      const targetLayer = layerById.get(target.id) ?? 0;
      if (targetLayer <= fromLayer) {
        return;
      }
      incomingById.set(target.id, [
        ...(incomingById.get(target.id) ?? []),
        {
          from: block.id,
          fromLayer,
          outgoingIndex,
          total: outgoing.length,
        },
      ]);
    });
  }
  return incomingById;
}

function autoLayoutOrderScore(
  block: WorkflowBlock,
  incomingById: Map<
    string,
    { from: string; fromLayer: number; outgoingIndex: number; total: number }[]
  >,
  orderById: Map<string, number>,
  originalIndex: Map<string, number>,
) {
  const incoming = incomingById.get(block.id) ?? [];
  if (incoming.length === 0) {
    return originalIndex.get(block.id) ?? 0;
  }
  const totalScore = incoming.reduce((sum, edge) => {
    const parentOrder = orderById.get(edge.from) ?? 0;
    const branchOffset = (edge.outgoingIndex - (edge.total - 1) / HALF) * 0.5;
    return sum + parentOrder + branchOffset;
  }, 0);
  return totalScore / incoming.length;
}

export function routeEdges(nodes: CanvasNode[]): RoutedEdge[] {
  const byId = new Map(nodes.map((node) => [node.block.id, node]));
  const incomingCount = new Map<string, number>();
  for (const node of nodes) {
    for (const outgoing of node.block.outgoing ?? []) {
      const target = byId.get(outgoing.to);
      if (!target || isBackwardLoopRepeat(node, target, outgoing)) {
        continue;
      }
      incomingCount.set(
        outgoing.to,
        (incomingCount.get(outgoing.to) ?? 0) + COUNT_INCREMENT,
      );
    }
  }
  const incomingIndex = new Map<string, number>();
  const edges = nodes.flatMap((source) => {
    return (source.block.outgoing ?? []).flatMap((outgoing, outgoingIndex) => {
      const target = byId.get(outgoing.to);
      if (!target) {
        return [];
      }
      const edgeId = outgoing.id || `${source.block.id}->${target.block.id}`;
      const loopBack = isBackwardLoopRepeat(source, target, outgoing);
      const index = loopBack ? 0 : (incomingIndex.get(target.block.id) ?? 0);
      if (!loopBack) {
        incomingIndex.set(target.block.id, index + COUNT_INCREMENT);
      }
      const total = loopBack
        ? COUNT_INCREMENT
        : (incomingCount.get(target.block.id) ?? COUNT_INCREMENT);
      const sourceTotal = source.block.outgoing?.length ?? COUNT_INCREMENT;
      const sourceHandle = sourceHandleFor(
        edgeId,
        source,
        target,
        outgoing,
        outgoingIndex,
        sourceTotal,
      );
      const targetHandle = targetHandleFor(
        edgeId,
        target,
        source,
        outgoing,
        index,
        total,
      );
      const sourcePoint = portOnSide(
        source,
        sourceHandle.side,
        sourceHandle.offset,
      );
      const targetPoint = portOnSide(
        target,
        targetHandle.side,
        targetHandle.offset,
      );
      const loopBackRoute = loopBackEdgeRoute(source, target, outgoing);
      const gap = targetPoint.x - sourcePoint.x;
      const midX = Math.round((sourcePoint.x + targetPoint.x) / HALF);
      const labelY =
        Math.round((sourcePoint.y + targetPoint.y) / HALF) - LABEL_Y_OFFSET;
      const gatewayRoute =
        !loopBackRoute && isGateway(source.block.kind)
          ? gatewayForwardEdgeRoute(sourcePoint, targetPoint, sourceHandle.side)
          : null;
      const annotationX =
        outgoing.layout?.annotationX ??
        loopBackRoute?.annotationX ??
        annotationXForForwardEdge(source, target, sourcePoint, gap, midX);
      const annotationY =
        outgoing.layout?.annotationY ??
        loopBackRoute?.annotationY ??
        annotationYForForwardEdge(
          source,
          sourceHandle.side,
          labelY,
          outgoingIndex,
          gatewayRoute?.annotationY,
        );
      return [
        {
          id: edgeId,
          from: source.block.id,
          to: target.block.id,
          sourceHandle,
          targetHandle,
          label: outgoing.label,
          condition: outgoing.condition,
          default: outgoing.default,
          annotation: outgoing.annotation,
          loopRole: outgoing.loopRole,
          delay: outgoing.delay,
          labelX: loopBackRoute?.labelX ?? gatewayRoute?.labelX ?? midX,
          labelY: loopBackRoute?.labelY ?? gatewayRoute?.labelY ?? labelY,
          annotationX,
          annotationY,
          defaultMarker: outgoing.default
            ? defaultMarker(sourcePoint)
            : undefined,
          path:
            loopBackRoute?.path ??
            gatewayRoute?.path ??
            orthogonalPath(sourcePoint, targetPoint),
        },
      ];
    });
  });
  return avoidLabelNodeOverlaps(avoidAnnotationOverlaps(edges), nodes);
}

function annotationYForForwardEdge(
  source: CanvasNode,
  sourceSide: PortSide,
  labelY: number,
  outgoingIndex: number,
  gatewayAnnotationY?: number,
) {
  if (!isGateway(source.block.kind)) {
    return labelY + ANNOTATION_Y_OFFSET + outgoingIndex * ANNOTATION_STACK_GAP;
  }
  if (sourceSide === "top") {
    return source.y - ANNOTATION_BOX_HEIGHT - ANNOTATION_COLLISION_GAP;
  }
  if (sourceSide === "bottom") {
    return source.y + source.height + ANNOTATION_COLLISION_GAP;
  }
  if (sourceSide === "right") {
    return (
      source.y +
      source.height +
      ANNOTATION_COLLISION_GAP +
      outgoingIndex * ANNOTATION_STACK_GAP
    );
  }
  return (
    gatewayAnnotationY ??
    labelY + ANNOTATION_Y_OFFSET + outgoingIndex * ANNOTATION_STACK_GAP
  );
}

function avoidLabelNodeOverlaps(edges: RoutedEdge[], nodes: CanvasNode[]) {
  const labeled = edges.filter((edge) => labelText(edge));
  const annotationBoxes = edges
    .filter((edge) => edge.annotation)
    .map((edge) => ({
      x: edge.annotationX,
      y: edge.annotationY,
      width: ANNOTATION_BOX_WIDTH,
      height: ANNOTATION_BOX_HEIGHT,
    }));
  const blockers = [...nodes, ...annotationBoxes];
  for (const edge of labeled) {
    for (const _ of blockers) {
      const box = labelBox(edge);
      const overlap = blockers.find((blocker) => rectsOverlapBox(box, blocker));
      if (!overlap) {
        break;
      }
      edge.labelY = overlap.y - LABEL_NODE_GAP - LABEL_BOX_HEIGHT / HALF;
    }
  }
  return edges;
}

function labelText(edge: RoutedEdge) {
  if (edge.label) {
    return edge.label;
  }
  if (edge.condition) {
    return edge.condition;
  }
  if (edge.default) {
    return "default";
  }
  return edge.loopRole;
}

function labelBox(edge: RoutedEdge) {
  const text = labelText(edge) ?? "";
  const width = Math.min(
    LABEL_BOX_MAX_WIDTH,
    Math.max(
      LABEL_BOX_MIN_WIDTH,
      text.length * LABEL_BOX_CHAR_WIDTH + LABEL_BOX_HORIZONTAL_PADDING,
    ),
  );
  return {
    x: edge.labelX - width / HALF,
    y: edge.labelY - LABEL_BOX_HEIGHT / HALF,
    width,
    height: LABEL_BOX_HEIGHT,
  };
}

function avoidAnnotationOverlaps(edges: RoutedEdge[]) {
  const annotated = edges
    .filter((edge) => edge.annotation)
    .sort(
      (a, b) => a.annotationX - b.annotationX || a.annotationY - b.annotationY,
    );

  for (let index = 0; index < annotated.length; index++) {
    const edge = annotated[index];
    for (let previousIndex = 0; previousIndex < index; previousIndex++) {
      const previous = annotated[previousIndex];
      if (!annotationBoxesOverlap(previous, edge)) {
        continue;
      }
      edge.annotationY =
        previous.annotationY + ANNOTATION_BOX_HEIGHT + ANNOTATION_COLLISION_GAP;
    }
  }
  return edges;
}

function annotationBoxesOverlap(a: RoutedEdge, b: RoutedEdge) {
  return (
    a.annotationX < b.annotationX + ANNOTATION_BOX_WIDTH &&
    a.annotationX + ANNOTATION_BOX_WIDTH > b.annotationX &&
    a.annotationY < b.annotationY + ANNOTATION_BOX_HEIGHT &&
    a.annotationY + ANNOTATION_BOX_HEIGHT > b.annotationY
  );
}

function annotationXForForwardEdge(
  source: CanvasNode,
  target: CanvasNode,
  sourcePoint: Port,
  gap: number,
  midX: number,
) {
  const afterSource = Math.max(
    sourcePoint.x + ANNOTATION_FROM_SOURCE_X,
    source.x + source.width + ANNOTATION_FROM_SOURCE_X,
  );
  const beforeTarget = target.x - ANNOTATION_TARGET_PADDING;
  if (gap >= MIN_TEXT_EDGE_GAP) {
    return Math.min(afterSource, beforeTarget);
  }
  return Math.min(midX + ANNOTATION_FROM_MID_X, beforeTarget);
}

function loopBackEdgeRoute(
  source: CanvasNode,
  target: CanvasNode,
  edge: NonNullable<WorkflowBlock["outgoing"]>[number],
) {
  if (
    !isRepeatBackRole(edge.loopRole) ||
    centerOf(target).x > centerOf(source).x
  ) {
    return null;
  }
  const sourcePoint = portOnSide(source, "top", 0);
  const targetPoint = portOnSide(target, "top", 0);
  const laneY = Math.min(source.y, target.y) - LOOP_BACK_LANE_GAP;
  const labelX = Math.round((sourcePoint.x + targetPoint.x) / HALF);
  const minAnnotationX =
    Math.min(source.x, target.x) +
    target.width +
    LOOP_BACK_ANNOTATION_X_PADDING;
  const maxAnnotationX =
    Math.max(source.x, target.x) -
    LOOP_BACK_ANNOTATION_WIDTH -
    LOOP_BACK_ANNOTATION_X_PADDING;
  const annotationX =
    maxAnnotationX >= minAnnotationX
      ? minAnnotationX
      : labelX - LOOP_BACK_ANNOTATION_WIDTH / HALF;

  return {
    labelX,
    labelY: laneY - LOOP_BACK_LABEL_OFFSET,
    annotationX: Math.round(annotationX),
    annotationY: laneY + LOOP_BACK_ANNOTATION_Y_OFFSET,
    path: `M ${sourcePoint.x} ${sourcePoint.y} L ${sourcePoint.x} ${laneY} L ${targetPoint.x} ${laneY} L ${targetPoint.x} ${targetPoint.y}`,
  };
}

function gatewayForwardEdgeRoute(
  source: Port,
  target: Port,
  sourceSide: PortSide,
) {
  const targetStub = {
    x: target.x + target.dx * PORT_STUB,
    y: target.y + target.dy * PORT_STUB,
  };
  const laneY =
    sourceSide === "top"
      ? source.y - PORT_STUB
      : sourceSide === "bottom"
        ? source.y + PORT_STUB
        : source.y;
  const laneX =
    sourceSide === "left"
      ? source.x - PORT_STUB
      : sourceSide === "right"
        ? source.x + PORT_STUB
        : source.x;

  if (sourceSide === "top" || sourceSide === "bottom") {
    const path = `M ${source.x} ${source.y} L ${source.x} ${laneY} L ${targetStub.x} ${laneY} L ${targetStub.x} ${targetStub.y} L ${target.x} ${target.y}`;
    return {
      path,
      labelX: Math.round((source.x + target.x) / HALF),
      labelY: laneY - LABEL_Y_OFFSET,
      annotationY: laneY + GATEWAY_ANNOTATION_LANE_OFFSET,
    };
  }

  const path = `M ${source.x} ${source.y} L ${laneX} ${source.y} L ${laneX} ${targetStub.y} L ${target.x} ${targetStub.y} L ${target.x} ${target.y}`;
  return {
    path,
    labelX: laneX,
    labelY: Math.round((source.y + target.y) / HALF) - LABEL_Y_OFFSET,
    annotationY: source.y + GATEWAY_ANNOTATION_LANE_OFFSET,
  };
}

function isBackwardLoopRepeat(
  source: CanvasNode,
  target: CanvasNode,
  edge: NonNullable<WorkflowBlock["outgoing"]>[number],
) {
  return (
    isRepeatBackRole(edge.loopRole) && centerOf(target).x <= centerOf(source).x
  );
}

function avoidNodeOverlaps(nodes: CanvasNode[]) {
  for (let pass = 0; pass < nodes.length * nodes.length; pass++) {
    let shifted = false;
    const ordered = [...nodes].sort((a, b) => a.x - b.x || a.y - b.y);
    for (let index = 0; index < ordered.length; index++) {
      for (
        let nextIndex = index + COUNT_INCREMENT;
        nextIndex < ordered.length;
        nextIndex++
      ) {
        const current = ordered[index];
        const next = ordered[nextIndex];
        if (!rectsOverlap(current, next, NODE_PADDING)) {
          continue;
        }
        next.y = current.y + current.height + NODE_PADDING;
        shifted = true;
      }
    }
    if (!shifted) {
      return;
    }
  }
}

function applyBranchSubtreeSpacing(nodes: CanvasNode[]) {
  const byId = new Map(nodes.map((node) => [node.block.id, node]));
  const incomingCount = new Map<string, number>();
  for (const node of nodes) {
    for (const edge of node.block.outgoing ?? []) {
      incomingCount.set(edge.to, (incomingCount.get(edge.to) ?? 0) + 1);
    }
  }

  const sources = [...nodes].sort((a, b) => a.x - b.x || a.y - b.y);
  for (const source of sources) {
    const targets = (source.block.outgoing ?? [])
      .flatMap((edge) => {
        const target = byId.get(edge.to);
        return target && target.x > source.x ? [target] : [];
      })
      .sort((a, b) => a.y - b.y || a.x - b.x);
    if (targets.length <= COUNT_INCREMENT) {
      continue;
    }

    let previousBottom = Number.NEGATIVE_INFINITY;
    for (const target of targets) {
      const reach = branchVerticalReach(target, byId, incomingCount);
      const minimumTop = previousBottom + NODE_PADDING;
      if (reach.top < minimumTop) {
        shiftSubgraphY(
          nodes,
          byId,
          incomingCount,
          target.block.id,
          minimumTop - reach.top,
        );
      }
      previousBottom = Math.max(
        previousBottom,
        branchVerticalReach(target, byId, incomingCount).bottom,
      );
    }
  }
}

function branchVerticalReach(
  root: CanvasNode,
  byId: Map<string, CanvasNode>,
  incomingCount: Map<string, number>,
) {
  const branch = reachableBranchNodes(root.block.id, byId, incomingCount);
  return branch.reduce(
    (reach, node) => ({
      top: Math.min(reach.top, node.y),
      bottom: Math.max(reach.bottom, node.y + node.height),
    }),
    { top: root.y, bottom: root.y + root.height },
  );
}

function shiftSubgraphY(
  nodes: CanvasNode[],
  byId: Map<string, CanvasNode>,
  incomingCount: Map<string, number>,
  rootId: string,
  deltaY: number,
) {
  const branch = new Set(
    reachableBranchNodes(rootId, byId, incomingCount).map(
      (node) => node.block.id,
    ),
  );
  for (const node of nodes) {
    if (branch.has(node.block.id)) {
      node.y += deltaY;
    }
  }
}

function reachableBranchNodes(
  rootId: string,
  byId: Map<string, CanvasNode>,
  incomingCount: Map<string, number>,
) {
  const root = byId.get(rootId);
  if (!root) {
    return [];
  }
  const visited = new Set<string>();
  const branch: CanvasNode[] = [];
  const queue = [rootId];
  for (const nodeId of queue) {
    const node = byId.get(nodeId);
    if (!node || visited.has(node.block.id)) {
      continue;
    }
    visited.add(node.block.id);
    branch.push(node);
    for (const edge of node.block.outgoing ?? []) {
      const next = byId.get(edge.to);
      if (
        next &&
        next.x >= root.x &&
        (incomingCount.get(next.block.id) ?? 0) <= COUNT_INCREMENT
      ) {
        queue.push(next.block.id);
      }
    }
  }
  return branch;
}

function rectsOverlap(a: CanvasNode, b: CanvasNode, padding: number) {
  return (
    a.x - padding < b.x + b.width + padding &&
    a.x + a.width + padding > b.x - padding &&
    a.y - padding < b.y + b.height + padding &&
    a.y + a.height + padding > b.y - padding
  );
}

function rectsOverlapBox(
  a: { x: number; y: number; width: number; height: number },
  b: { x: number; y: number; width: number; height: number },
) {
  return (
    a.x < b.x + b.width &&
    a.x + a.width > b.x &&
    a.y < b.y + b.height &&
    a.y + a.height > b.y
  );
}

function applyHorizontalTextSpacing(nodes: CanvasNode[]) {
  const byId = new Map(nodes.map((node) => [node.block.id, node]));
  for (const _ of nodes) {
    let shifted = false;
    for (const source of nodes) {
      for (const edge of source.block.outgoing ?? []) {
        const target = byId.get(edge.to);
        if (!target || target.x <= source.x) {
          continue;
        }
        const requiredGap = edgeNeedsTextSpace(edge)
          ? MIN_TEXT_EDGE_GAP
          : MIN_EDGE_GAP;
        const actualGap = target.x - (source.x + source.width);
        if (actualGap >= requiredGap) {
          continue;
        }
        shiftSubgraph(nodes, target.block.id, requiredGap - actualGap);
        shifted = true;
      }
    }
    if (!shifted) {
      break;
    }
  }
}

function edgeNeedsTextSpace(
  edge: NonNullable<WorkflowBlock["outgoing"]>[number],
) {
  return Boolean(
    edge.annotation || edge.label || edge.condition || edge.default,
  );
}

function shiftSubgraph(nodes: CanvasNode[], rootId: string, deltaX: number) {
  const byId = new Map(nodes.map((node) => [node.block.id, node]));
  const root = byId.get(rootId);
  if (!root) {
    return;
  }
  const visited = new Set<string>();
  const queue = [rootId];
  for (const nodeId of queue) {
    const node = byId.get(nodeId);
    if (!node || visited.has(node.block.id)) {
      continue;
    }
    visited.add(node.block.id);
    for (const edge of node.block.outgoing ?? []) {
      const next = byId.get(edge.to);
      if (next && next.x >= root.x) {
        queue.push(next.block.id);
      }
    }
  }
  for (const node of nodes) {
    if (visited.has(node.block.id) || node.x > root.x) {
      node.x += deltaX;
    }
  }
}

function outgoingOffset(index: number, total: number) {
  return (index - (total - COUNT_INCREMENT) / HALF) * OUTGOING_PORT_GAP;
}

function incomingOffset(index: number, total: number) {
  return (index - (total - COUNT_INCREMENT) / HALF) * INCOMING_PORT_GAP;
}

type PortSide = "left" | "right" | "top" | "bottom";
type Port = { x: number; y: number; dx: number; dy: number };

function sourceHandleFor(
  edgeId: string,
  source: CanvasNode,
  target: CanvasNode,
  edge: NonNullable<WorkflowBlock["outgoing"]>[number],
  index: number,
  total: number,
): RoutedHandle {
  if (
    isRepeatBackRole(edge.loopRole) &&
    centerOf(target).x <= centerOf(source).x
  ) {
    return { id: `source-${edgeId}`, side: "top", offset: 0 };
  }
  if (isGateway(source.block.kind)) {
    return {
      id: `source-${edgeId}`,
      side: gatewaySideToward(source, target, index, total),
      offset: 0,
    };
  }
  if (total > COUNT_INCREMENT) {
    const sourceCenter = centerOf(source);
    const targetCenter = centerOf(target);
    const verticalTolerance = Math.max(source.height, target.height) / 3;
    if (targetCenter.y < sourceCenter.y - verticalTolerance) {
      return { id: `source-${edgeId}`, side: "top", offset: 0 };
    }
    if (targetCenter.y > sourceCenter.y + verticalTolerance) {
      return { id: `source-${edgeId}`, side: "bottom", offset: 0 };
    }
  }
  const side = sideToward(source, target);
  return { id: `source-${edgeId}`, side, offset: outgoingOffset(index, total) };
}

function targetHandleFor(
  edgeId: string,
  target: CanvasNode,
  source: CanvasNode,
  edge: NonNullable<WorkflowBlock["outgoing"]>[number],
  index: number,
  total: number,
): RoutedHandle {
  if (
    isRepeatBackRole(edge.loopRole) &&
    centerOf(target).x <= centerOf(source).x
  ) {
    return { id: `target-${edgeId}`, side: "top", offset: 0 };
  }
  if (isGateway(target.block.kind)) {
    return {
      id: `target-${edgeId}`,
      side: sideToward(target, source),
      offset: 0,
    };
  }
  const side = sideToward(target, source);
  return { id: `target-${edgeId}`, side, offset: incomingOffset(index, total) };
}

function gatewaySideToward(
  source: CanvasNode,
  target: CanvasNode,
  index: number,
  total: number,
): PortSide {
  if (total > COUNT_INCREMENT) {
    const sourceCenter = centerOf(source);
    const targetCenter = centerOf(target);
    const verticalTolerance = Math.max(source.height, target.height) / 3;
    if (index === 0 && targetCenter.y < sourceCenter.y - verticalTolerance) {
      return "top";
    }
    if (
      index === total - COUNT_INCREMENT &&
      targetCenter.y > sourceCenter.y + verticalTolerance
    ) {
      return "bottom";
    }
    if (index === 0) {
      return "top";
    }
    if (index === total - COUNT_INCREMENT) {
      return "bottom";
    }
    return horizontalSideToward(source, target);
  }
  return sideToward(source, target);
}

function sideToward(from: CanvasNode, to: CanvasNode): PortSide {
  const fromCenter = centerOf(from);
  const toCenter = centerOf(to);
  const dx = toCenter.x - fromCenter.x;
  const dy = toCenter.y - fromCenter.y;
  if (Math.abs(dx) >= Math.abs(dy)) {
    return dx >= 0 ? "right" : "left";
  }
  return dy >= 0 ? "bottom" : "top";
}

function horizontalSideToward(from: CanvasNode, to: CanvasNode): PortSide {
  return centerOf(to).x >= centerOf(from).x ? "right" : "left";
}

function portOnSide(node: CanvasNode, side: string, offset: number): Port {
  if (isGateway(node.block.kind)) {
    return gatewayCornerPort(node, side);
  }
  switch (side) {
    case "left":
      return {
        x: node.x,
        y: node.y + node.height / HALF + offset,
        dx: -1,
        dy: 0,
      };
    case "top":
      return {
        x: node.x + node.width / HALF + offset,
        y: node.y,
        dx: 0,
        dy: -1,
      };
    case "bottom":
      return {
        x: node.x + node.width / HALF + offset,
        y: node.y + node.height,
        dx: 0,
        dy: 1,
      };
    default:
      return {
        x: node.x + node.width,
        y: node.y + node.height / HALF + offset,
        dx: 1,
        dy: 0,
      };
  }
}

function gatewayCornerPort(node: CanvasNode, side: string): Port {
  const center = centerOf(node);
  switch (side) {
    case "left":
      return {
        x: node.x - ROTATED_CORNER_OFFSET,
        y: center.y,
        dx: -1,
        dy: 0,
      };
    case "top":
      return {
        x: center.x,
        y: node.y - ROTATED_CORNER_OFFSET,
        dx: 0,
        dy: -1,
      };
    case "bottom":
      return {
        x: center.x,
        y: node.y + node.height + ROTATED_CORNER_OFFSET,
        dx: 0,
        dy: 1,
      };
    default:
      return {
        x: node.x + node.width + ROTATED_CORNER_OFFSET,
        y: center.y,
        dx: 1,
        dy: 0,
      };
  }
}

function centerOf(node: CanvasNode) {
  return { x: node.x + node.width / HALF, y: node.y + node.height / HALF };
}

function detailRowCount(blockOrKind: WorkflowBlock | string) {
  if (typeof blockOrKind === "string") {
    return 0;
  }
  return [
    blockOrKind.description,
    blockOrKind.topic,
    blockOrKind.duration,
    blockOrKind.retry,
  ].filter(Boolean).length;
}

function orthogonalPath(source: Port, target: Port) {
  if (
    source.dy === 0 &&
    target.dy === 0 &&
    Math.abs(source.y - target.y) <= STRAIGHT_EDGE_TOLERANCE
  ) {
    return `M ${source.x} ${source.y} L ${target.x} ${target.y}`;
  }
  if (
    source.dx === 0 &&
    target.dx === 0 &&
    Math.abs(source.x - target.x) <= STRAIGHT_EDGE_TOLERANCE
  ) {
    return `M ${source.x} ${source.y} L ${target.x} ${target.y}`;
  }
  const sourceStub = {
    x: source.x + source.dx * PORT_STUB,
    y: source.y + source.dy * PORT_STUB,
  };
  const targetStub = {
    x: target.x + target.dx * PORT_STUB,
    y: target.y + target.dy * PORT_STUB,
  };
  if (source.dy === 0 && target.dy === 0) {
    const midX = Math.round((sourceStub.x + targetStub.x) / HALF);
    return `M ${source.x} ${source.y} L ${sourceStub.x} ${sourceStub.y} L ${midX} ${sourceStub.y} L ${midX} ${targetStub.y} L ${targetStub.x} ${targetStub.y} L ${target.x} ${target.y}`;
  }
  if (source.dx === 0 && target.dx === 0) {
    const midY = Math.round((sourceStub.y + targetStub.y) / HALF);
    return `M ${source.x} ${source.y} L ${sourceStub.x} ${sourceStub.y} L ${sourceStub.x} ${midY} L ${targetStub.x} ${midY} L ${targetStub.x} ${targetStub.y} L ${target.x} ${target.y}`;
  }
  return `M ${source.x} ${source.y} L ${sourceStub.x} ${sourceStub.y} L ${targetStub.x} ${sourceStub.y} L ${targetStub.x} ${targetStub.y} L ${target.x} ${target.y}`;
}

function defaultMarker(point: Port) {
  const base = {
    x: point.x + point.dx * DEFAULT_MARKER_DISTANCE,
    y: point.y + point.dy * DEFAULT_MARKER_DISTANCE,
  };
  return {
    x1: base.x - DEFAULT_MARKER_SLASH_X,
    y1: base.y + DEFAULT_MARKER_SLASH_Y,
    x2: base.x + DEFAULT_MARKER_SLASH_X,
    y2: base.y - DEFAULT_MARKER_SLASH_Y,
  };
}

function isGateway(kind: string) {
  return isGatewayBlockKind(kind);
}

function isEvent(kind: string) {
  return isEventBlockKind(kind);
}

function isRepeatBackRole(role?: string) {
  return role === "repeat" || role === "again";
}

export function snap(value: number) {
  return Math.round(value / SNAP_GRID_SIZE) * SNAP_GRID_SIZE;
}
