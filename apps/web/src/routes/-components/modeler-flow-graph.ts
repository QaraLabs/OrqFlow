import type {
  OrqDocument,
  OrqFlowRoute,
  OrqFlowStep,
  OrqLayout,
  WorkflowBlock,
  WorkflowEdge,
} from "./types";

import { blockKindLabel } from "./block-metadata";

export type PaletteBlockKind =
  | "service"
  | "task"
  | "wait"
  | "choose"
  | "fork"
  | "join"
  | "race"
  | "repeat"
  | "end";

export const MODELER_BLOCK_DRAG_MIME = "application/x-orqflow-modeler-block";

let activePaletteDragKind: PaletteBlockKind | null = null;

export function beginModelerBlockDrag(kind: PaletteBlockKind) {
  activePaletteDragKind = kind;
}

export function clearModelerBlockDrag() {
  activePaletteDragKind = null;
}

export function currentModelerBlockDrag() {
  return activePaletteDragKind;
}

export const MODELER_PALETTE: Array<{
  kind: PaletteBlockKind;
  label: string;
  description: string;
}> = [
  {
    kind: "service",
    label: "Cube",
    description: "Run a cube step",
  },
  {
    kind: "task",
    label: "Task",
    description: "Create a pending task",
  },
  {
    kind: "wait",
    label: "Wait",
    description: "Wait for a receiver or duration",
  },
  {
    kind: "choose",
    label: "Choose",
    description: "Choose a route",
  },
  {
    kind: "fork",
    label: "Fork",
    description: "Fan out all branches",
  },
  {
    kind: "join",
    label: "Join",
    description: "Wait for branches",
  },
  {
    kind: "race",
    label: "Race",
    description: "First event wins",
  },
  {
    kind: "repeat",
    label: "Repeat",
    description: "Bounded delayed loop",
  },
  {
    kind: "end",
    label: "End",
    description: "Complete the flow",
  },
];

export function buildFlowBlocksFromDocument(
  document: OrqDocument | null,
  flowName: string,
) {
  if (!document || !flowName) {
    return [] satisfies WorkflowBlock[];
  }

  const flow = document.flows?.find((item) => item.name === flowName);
  if (!flow) {
    return [] satisfies WorkflowBlock[];
  }

  const blocks: WorkflowBlock[] = [];
  const stepIndexByID = new Map<string, number>();
  const joinArrivalByID = new Map<
    string,
    { joinID: string; label: string; optional?: boolean }
  >();
  const layoutByID = new Map(
    layoutForFlow(document, flowName).blocks?.map((block) => [
      block.blockId,
      { x: block.x, y: block.y },
    ]) ?? [],
  );
  for (const step of flow.steps ?? []) {
    if (step.kind !== "join") {
      continue;
    }
    const joinID = stepID(step.name);
    for (const route of step.routes ?? []) {
      joinArrivalByID.set(stepID(route.target), {
        joinID,
        label: route.optional ? `${route.target} optional` : route.target,
        optional: route.optional,
      });
    }
  }

  const startStep = flow.steps?.find((step) => step.kind === "start");
  const firstStep = startStep
    ? flow.steps?.find((step) => step.name === startStep.next)
    : flow.steps?.[0];
  blocks.push({
    id: "start",
    title: "Start",
    kind: "start",
    sourceName: "start",
    description: flow.receiver ? `Receive ${flow.receiver}` : undefined,
    topic: flow.receiver,
    outgoing: firstStep
      ? [
          {
            id: edgeID("start", stepID(firstStep.name), 0, false),
            from: "start",
            to: stepID(startStep?.next ?? firstStep.name),
          },
        ]
      : [],
    layout: layoutByID.get("start"),
  });

  for (const step of flow.steps ?? []) {
    if (step.kind === "start") {
      continue;
    }
    const id = stepID(step.name);
    stepIndexByID.set(id, blocks.length);
    blocks.push({
      id,
      title: humanizeName(step.name),
      sourceName: step.name,
      kind: step.kind,
      description: step.note,
      deprecated: step.deprecated,
      topic: step.cube ?? step.receiver,
      duration: step.duration,
      cube: step.cube,
      task: step.task,
      receiver: step.receiver,
      mode: step.mode,
      endStatus: step.status,
      rollback: step.rollback,
      note: step.note,
      color: step.color,
      layout: layoutByID.get(id),
      outgoing: buildStepEdges(step).map((edge, index) => ({
        ...edge,
        id: edgeID(id, edge.to, index, isGatewayKind(step.kind)),
      })),
    });
  }

  for (const block of blocks) {
    block.outgoing = (block.outgoing ?? []).map((edge) => ({
      ...edge,
      from: block.id,
      ...resolveVisualEdgeTarget(edge, joinArrivalByID, block.id),
    }));
  }

  return blocks;
}

function resolveVisualEdgeTarget(
  edge: WorkflowEdge,
  joinArrivalByID: Map<
    string,
    { joinID: string; label: string; optional?: boolean }
  >,
  from: string,
) {
  const to = stepID(edge.to);
  const joinArrival = joinArrivalByID.get(to);
  if (!joinArrival || joinArrival.joinID === from) {
    return { to };
  }
  return {
    to: joinArrival.joinID,
    label: edge.label ?? joinArrival.label,
  };
}

export function applyBlocksToDocumentFlow(
  document: OrqDocument,
  flowName: string,
  blocks: WorkflowBlock[],
) {
  const flows = [...(document.flows ?? [])];
  const flowIndex = flows.findIndex((item) => item.name === flowName);
  if (flowIndex < 0) {
    return document;
  }

  const current = flows[flowIndex];
  const blocksByID = new Map(blocks.map((block) => [block.id, block]));
  const existingByID = new Map(
    (current.steps ?? []).map((step) => [stepID(step.name), step]),
  );
  const startTarget = blocks.find((block) => block.id === "start")
    ?.outgoing?.[0]?.to;
  const orderedBlocks = orderFlowBlocks(blocks, startTarget);
  const steps = orderedBlocks.map((block) =>
    blockToStep(block, blocksByID, existingByID.get(block.id)),
  );
  flows[flowIndex] = {
    ...current,
    steps,
  };

  return {
    ...document,
    flows,
    layouts: updateLayoutBlocks(document.layouts ?? [], flowName, blocks),
  };
}

export function createPaletteBlock(
  document: OrqDocument | null,
  _flowName: string,
  kind: PaletteBlockKind,
  blocks: WorkflowBlock[],
  position?: { x: number; y: number },
) {
  const index = nextKindIndex(blocks, kind);
  const sourceName = uniqueStepName(kind, index, blocks);
  const id = stepID(sourceName);
  const title = humanizeName(sourceName);
  const layout = position ?? suggestedPosition(blocks);

  switch (kind) {
    case "service":
      return {
        id,
        title,
        sourceName,
        kind,
        cube: firstCubeReference(document),
        topic: firstCubeReference(document),
        color: "blue" as const,
        layout,
        outgoing: [],
      } satisfies WorkflowBlock;
    case "wait":
      return {
        id,
        title,
        sourceName,
        kind,
        duration: "1s",
        color: "amber" as const,
        layout,
        outgoing: [],
      } satisfies WorkflowBlock;
    case "repeat":
      return {
        id,
        title: blockKindLabel(kind),
        sourceName,
        kind,
        color: "purple" as const,
        layout,
        outgoing: [],
      } satisfies WorkflowBlock;
    default:
      return {
        id,
        title,
        sourceName,
        kind,
        color: "green" as const,
        layout,
        outgoing: [],
      } satisfies WorkflowBlock;
  }
}

export function connectFlowBlocks(
  blocks: WorkflowBlock[],
  from: string,
  to: string,
) {
  if (to === "start") {
    return blocks;
  }

  return blocks.map((block) => {
    if (block.id !== from) {
      return block;
    }

    if (from === to) {
      return block;
    }

    if (block.id === "start") {
      return {
        ...block,
        outgoing: [{ id: edgeID("start", to, 0, false), from, to }],
      };
    }

    if (isGatewayKind(block.kind)) {
      const nextOutgoing = [...(block.outgoing ?? [])];
      const existingIndex = nextOutgoing.findIndex((edge) => edge.to === to);
      if (existingIndex >= 0) {
        return block;
      }
      nextOutgoing.push(defaultGatewayEdge(block.kind, from, to, nextOutgoing));
      return {
        ...block,
        outgoing: nextOutgoing.map((edge, index) => ({
          ...edge,
          id: edgeID(from, edge.to, index, true),
        })),
      };
    }

    return {
      ...block,
      outgoing: [{ id: edgeID(from, to, 0, false), from, to }],
    };
  });
}

export function updateBlockLayout(
  blocks: WorkflowBlock[],
  blockID: string,
  position: { x: number; y: number },
) {
  return blocks.map((block) =>
    block.id === blockID
      ? {
          ...block,
          layout: { x: position.x, y: position.y },
        }
      : block,
  );
}

export function updateFlowEdgeAnnotation(
  blocks: WorkflowBlock[],
  edgeIDValue: string,
  annotation: string,
) {
  const trimmed = annotation.trim();
  return blocks.map((block) => ({
    ...block,
    outgoing: block.outgoing?.map((edge) =>
      edge.id === edgeIDValue
        ? {
            ...edge,
            annotation: trimmed || undefined,
          }
        : edge,
    ),
    note:
      block.outgoing?.some((edge) => edge.id === edgeIDValue) &&
      !isGatewayKind(block.kind)
        ? trimmed || undefined
        : block.note,
    description:
      block.outgoing?.some((edge) => edge.id === edgeIDValue) &&
      !isGatewayKind(block.kind)
        ? trimmed || undefined
        : block.description,
  }));
}

export function updateFlowEdgeDetails(
  blocks: WorkflowBlock[],
  edgeIDValue: string,
  updates: Partial<
    Pick<WorkflowEdge, "annotation" | "condition" | "default" | "loopRole">
  >,
) {
  return blocks.map((block) => {
    const matches = block.outgoing?.some((edge) => edge.id === edgeIDValue);
    if (!matches) {
      return block;
    }

    const outgoing = block.outgoing?.map((edge) => {
      if (edge.id !== edgeIDValue) {
        if (updates.default === true && isDefaultRouteGateway(block.kind)) {
          return {
            ...edge,
            default: false,
          };
        }
        return edge;
      }

      const nextEdge: WorkflowEdge = {
        ...edge,
        annotation:
          updates.annotation !== undefined
            ? trimmedOrUndefined(updates.annotation)
            : edge.annotation,
        condition:
          updates.condition !== undefined
            ? trimmedOrUndefined(updates.condition)
            : edge.condition,
        default: updates.default ?? edge.default,
        loopRole: updates.loopRole ?? edge.loopRole,
      };

      if (
        (block.kind === "loop_gateway" || block.kind === "repeat") &&
        nextEdge.loopRole
      ) {
        nextEdge.default = nextEdge.loopRole === "exit";
      }

      return nextEdge;
    });

    return {
      ...block,
      outgoing,
      note:
        !isGatewayKind(block.kind) && updates.annotation !== undefined
          ? trimmedOrUndefined(updates.annotation)
          : block.note,
      description:
        !isGatewayKind(block.kind) && updates.annotation !== undefined
          ? trimmedOrUndefined(updates.annotation)
          : block.description,
    };
  });
}

function blockToStep(
  block: WorkflowBlock,
  blocksByID: Map<string, WorkflowBlock>,
  existing?: OrqFlowStep,
) {
  const outgoing = block.outgoing ?? [];
  const nextEdge = outgoing.at(0);
  const step: OrqFlowStep = {
    name: block.sourceName ?? dslIdentifier(block.id),
    kind: block.kind,
    cube: block.cube ?? existing?.cube,
    task: block.task ?? existing?.task,
    receiver: block.receiver ?? existing?.receiver,
    duration: block.duration ?? existing?.duration,
    timeout: block.timeout ?? existing?.timeout,
    mode: block.mode ?? existing?.mode,
    status: block.endStatus ?? existing?.status,
    rollback: block.rollback ?? existing?.rollback,
    joinMode: existing?.joinMode,
    joinQuorum: existing?.joinQuorum,
    color: block.color ?? existing?.color,
    deprecated: block.deprecated ?? existing?.deprecated,
  };

  if (isGatewayKind(block.kind)) {
    if (block.kind === "join") {
      if (nextEdge && nextEdge.to !== "start" && blocksByID.has(nextEdge.to)) {
        step.next = targetIdentifier(nextEdge.to);
      }
      if (nextEdge?.annotation) {
        step.note = nextEdge.annotation;
      }
      step.routes = existing?.routes ?? [];
      return step;
    }
    if (block.kind === "repeat") {
      const timeoutEdge = outgoing.find((edge) => edge.loopRole === "time");
      if (timeoutEdge) {
        step.next = targetIdentifier(timeoutEdge.to);
        if (timeoutEdge.annotation) {
          step.note = timeoutEdge.annotation;
        }
      }
      const routeEdges = outgoing.filter((edge) => edge.loopRole !== "time");
      step.routes = routeEdges.map((edge, index) =>
        blockKindRoute(block.kind, edge, index, existing?.routes?.[index]),
      );
      return step;
    }
    step.routes = outgoing.map((edge, index) =>
      blockKindRoute(block.kind, edge, index, existing?.routes?.[index]),
    );
    return step;
  }

  if (nextEdge && nextEdge.to !== "start" && blocksByID.has(nextEdge.to)) {
    step.next = targetIdentifier(nextEdge.to);
  }
  if (nextEdge && nextEdge.annotation) {
    step.note = nextEdge.annotation;
  } else if (block.note) {
    step.note = block.note;
  } else if (existing?.note) {
    step.note = existing.note;
  }

  return step;
}

function blockKindRoute(
  kind: WorkflowBlock["kind"],
  edge: WorkflowEdge,
  index: number,
  existing?: OrqFlowRoute,
): OrqFlowRoute {
  if (kind === "loop_gateway" || kind === "repeat") {
    const role =
      edge.loopRole ??
      existing?.role ??
      (index === 0 ? (kind === "repeat" ? "again" : "repeat") : "exit");
    return {
      target: targetIdentifier(edge.to),
      condition: edge.condition ?? existing?.condition,
      default: edge.default ?? existing?.default ?? role === "exit",
      annotation: edge.annotation ?? existing?.annotation,
      delay: edge.delay ?? existing?.delay,
      role,
    };
  }
  return {
    target: targetIdentifier(edge.to),
    condition: edge.condition ?? existing?.condition,
    default: edge.default ?? resolveRouteDefault(kind, index, existing),
    annotation: edge.annotation ?? existing?.annotation,
  };
}

function resolveRouteDefault(
  kind: WorkflowBlock["kind"],
  index: number,
  existing?: OrqFlowRoute,
) {
  if (existing) {
    return existing.default === true ? true : undefined;
  }
  return kind === "exclusive_gateway" || kind === "inclusive_gateway"
    ? index === 0
      ? true
      : undefined
    : undefined;
}

function buildStepEdges(step: OrqFlowStep) {
  if (step.kind === "end") {
    return [] satisfies WorkflowEdge[];
  }
  if (step.kind === "join") {
    if (!step.next) {
      return [] satisfies WorkflowEdge[];
    }
    return [
      {
        id: edgeID(stepID(step.name), stepID(step.next), 0, false),
        from: stepID(step.name),
        to: stepID(step.next),
        annotation: step.note,
      },
    ] satisfies WorkflowEdge[];
  }
  if (step.kind === "repeat") {
    const routes = (step.routes ?? []).map((route, index) => ({
      id: edgeID(stepID(step.name), stepID(route.target), index, true),
      from: stepID(step.name),
      to: stepID(route.target),
      label: routeLabel(step.kind, route),
      condition: route.condition,
      default: route.default,
      annotation: route.annotation,
      loopRole: route.role,
      delay: route.delay,
    }));
    if (!step.next) {
      return routes satisfies WorkflowEdge[];
    }
    return [
      ...routes,
      {
        id: edgeID(stepID(step.name), stepID(step.next), routes.length, true),
        from: stepID(step.name),
        to: stepID(step.next),
        label: "timeout",
        annotation: step.note,
        loopRole: "time",
      },
    ] satisfies WorkflowEdge[];
  }
  if (isGatewayKind(step.kind)) {
    return (step.routes ?? []).map((route) => ({
      from: stepID(step.name),
      to: stepID(route.target),
      label: routeLabel(step.kind, route),
      condition: route.condition,
      default: route.default,
      annotation: route.annotation,
      loopRole: route.role,
      delay: route.delay,
    }));
  }
  if (!step.next) {
    return [] satisfies WorkflowEdge[];
  }
  return [
    {
      id: edgeID(stepID(step.name), stepID(step.next), 0, false),
      from: stepID(step.name),
      to: stepID(step.next),
      annotation: step.note,
    },
  ] satisfies WorkflowEdge[];
}

function routeLabel(kind: WorkflowBlock["kind"], route: OrqFlowRoute) {
  if ((kind === "loop_gateway" || kind === "repeat") && route.role) {
    return route.role;
  }
  if (route.default) {
    return "default";
  }
  return route.condition;
}

function layoutForFlow(document: OrqDocument, flowName: string) {
  return (
    document.layouts?.find((layout) => layout.flow === flowName) ?? {
      flow: flowName,
      blocks: [],
    }
  );
}

function updateLayoutBlocks(
  layouts: OrqLayout[],
  flowName: string,
  blocks: WorkflowBlock[],
) {
  const nextLayout: OrqLayout = {
    flow: flowName,
    blocks: blocks
      .filter((block) => block.layout)
      .map((block) => ({
        blockId: block.id,
        x: block.layout?.x ?? 0,
        y: block.layout?.y ?? 0,
      })),
  };
  const index = layouts.findIndex((layout) => layout.flow === flowName);
  if (index < 0) {
    return [...layouts, nextLayout];
  }
  return layouts.map((layout, itemIndex) =>
    itemIndex === index ? nextLayout : layout,
  );
}

function orderFlowBlocks(blocks: WorkflowBlock[], startTarget?: string) {
  const rest = blocks.filter((block) => block.id !== "start");
  if (!startTarget) {
    return rest;
  }
  const firstIndex = rest.findIndex((block) => block.id === startTarget);
  if (firstIndex < 0) {
    return rest;
  }
  return [rest[firstIndex], ...rest.filter((_, index) => index !== firstIndex)];
}

function defaultGatewayEdge(
  kind: WorkflowBlock["kind"],
  from: string,
  to: string,
  current: WorkflowEdge[],
) {
  if (kind === "loop_gateway" || kind === "repeat") {
    const repeatRole = kind === "repeat" ? "again" : "repeat";
    const hasRepeat = current.some((edge) => edge.loopRole === repeatRole);
    return {
      id: edgeID(from, to, current.length, true),
      from,
      to,
      default: !hasRepeat,
      loopRole: hasRepeat ? "exit" : repeatRole,
      label: hasRepeat ? "exit" : repeatRole,
    } satisfies WorkflowEdge;
  }

  const defaultEligible =
    kind === "exclusive_gateway" ||
    kind === "inclusive_gateway" ||
    kind === "choose";
  const hasDefault = current.some((edge) => edge.default);
  return {
    id: edgeID(from, to, current.length, true),
    from,
    to,
    default: defaultEligible ? !hasDefault : undefined,
    label: defaultEligible && !hasDefault ? "default" : undefined,
  } satisfies WorkflowEdge;
}

function trimmedOrUndefined(value: string) {
  const trimmed = value.trim();
  return trimmed || undefined;
}

function isDefaultRouteGateway(kind: WorkflowBlock["kind"]) {
  return (
    kind === "exclusive_gateway" ||
    kind === "inclusive_gateway" ||
    kind === "choose"
  );
}

function firstCubeReference(document: OrqDocument | null) {
  return document?.cubes?.[0]?.name ?? "";
}

function nextKindIndex(blocks: WorkflowBlock[], kind: PaletteBlockKind) {
  return (
    blocks.filter(
      (block) => block.kind === kind || block.id.startsWith(kindToName(kind)),
    ).length + 1
  );
}

function uniqueStepName(
  kind: PaletteBlockKind,
  index: number,
  blocks: WorkflowBlock[],
) {
  const base = `${kindToName(kind)}_${index}`;
  const used = new Set(
    blocks.map((block) => block.sourceName ?? dslIdentifier(block.id)),
  );
  if (!used.has(base)) {
    return base;
  }
  let cursor = index + 1;
  while (used.has(`${kindToName(kind)}_${cursor}`)) {
    cursor++;
  }
  return `${kindToName(kind)}_${cursor}`;
}

function kindToName(kind: PaletteBlockKind) {
  switch (kind) {
    case "service":
      return "cube";
    case "choose":
      return "choose";
    case "fork":
      return "fork";
    case "join":
      return "join";
    case "race":
      return "race";
    case "repeat":
      return "repeat";
    case "end":
      return "end";
    default:
      return kind;
  }
}

function suggestedPosition(blocks: WorkflowBlock[]) {
  const placed = blocks.filter((block) => block.layout);
  const maxX = Math.max(...placed.map((block) => block.layout?.x ?? 0), 132);
  const maxY = Math.max(...placed.map((block) => block.layout?.y ?? 0), 132);
  return { x: maxX + 528, y: maxY };
}

function stepID(name: string) {
  return kebabName(name);
}

function targetIdentifier(id: string) {
  return dslIdentifier(id);
}

function edgeID(from: string, to: string, index: number, indexed: boolean) {
  const base = `${from}->${to}`;
  return indexed ? `${base}-${index + 1}` : base;
}

function kebabName(name: string) {
  return name
    .trim()
    .replace(/([a-z0-9])([A-Z])/g, "$1-$2")
    .replace(/[_./\s-]+/g, "-")
    .toLowerCase()
    .replace(/^-+|-+$/g, "");
}

function dslIdentifier(id: string) {
  return id.trim().replace(/-/g, "_");
}

function humanizeName(name: string) {
  return name
    .replace(/[_./-]+/g, " ")
    .replace(/\b\w/g, (letter) => letter.toUpperCase());
}

function isGatewayKind(kind: WorkflowBlock["kind"]) {
  return (
    kind === "exclusive_gateway" ||
    kind === "loop_gateway" ||
    kind === "parallel_gateway" ||
    kind === "inclusive_gateway" ||
    kind === "choose" ||
    kind === "fork" ||
    kind === "join" ||
    kind === "race" ||
    kind === "repeat"
  );
}
