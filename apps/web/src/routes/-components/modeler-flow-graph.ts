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
  | "receive"
  | "task"
  | "timer"
  | "choose"
  | "fork"
  | "join"
  | "race"
  | "end"
  | "exclusive_gateway"
  | "loop_gateway"
  | "parallel_gateway"
  | "inclusive_gateway"
  | "kill"
  | "finish";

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
    kind: "receive",
    label: "Receiver",
    description: "Wait for a named receiver",
  },
  {
    kind: "task",
    label: "Task",
    description: "Human or design task",
  },
  {
    kind: "timer",
    label: "Timer",
    description: "Wait for a duration",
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
    kind: "end",
    label: "End",
    description: "Finish with a status",
  },
  {
    kind: "exclusive_gateway",
    label: "Exclusive",
    description: "Choose one route",
  },
  {
    kind: "loop_gateway",
    label: "Loop",
    description: "Repeat or exit",
  },
  {
    kind: "parallel_gateway",
    label: "Parallel",
    description: "Fan out all branches",
  },
  {
    kind: "inclusive_gateway",
    label: "Inclusive",
    description: "Fan out matching branches",
  },
  {
    kind: "kill",
    label: "Kill",
    description: "Terminate unsuccessfully",
  },
  {
    kind: "finish",
    label: "Finish",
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
  const layoutByID = new Map(
    layoutForFlow(document, flowName).blocks?.map((block) => [
      block.blockId,
      { x: block.x, y: block.y },
    ]) ?? [],
  );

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
      to: stepID(edge.to),
    }));
  }

  return blocks;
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
  flowName: string,
  kind: PaletteBlockKind,
  blocks: WorkflowBlock[],
) {
  const index = nextKindIndex(blocks, kind);
  const sourceName = uniqueStepName(kind, index, blocks);
  const id = stepID(sourceName);
  const title = humanizeName(sourceName);
  const layout = suggestedPosition(blocks);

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
    case "receive":
      return {
        id,
        title,
        sourceName,
        kind,
        receiver: firstReceiverReference(document, flowName),
        topic: firstReceiverReference(document, flowName),
        color: "amber" as const,
        layout,
        outgoing: [],
      } satisfies WorkflowBlock;
    case "timer":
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
    case "exclusive_gateway":
    case "loop_gateway":
    case "parallel_gateway":
    case "inclusive_gateway":
      return {
        id,
        title: blockKindLabel(kind),
        sourceName,
        kind,
        color: "purple" as const,
        layout,
        outgoing: [],
      } satisfies WorkflowBlock;
    case "kill":
      return {
        id,
        title,
        sourceName,
        kind,
        color: "black" as const,
        layout,
        outgoing: [],
      } satisfies WorkflowBlock;
    case "finish":
      return {
        id,
        title,
        sourceName,
        kind,
        color: "green" as const,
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

      if (block.kind === "loop_gateway" && nextEdge.loopRole) {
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
    color: block.color ?? existing?.color,
    deprecated: block.deprecated ?? existing?.deprecated,
  };

  if (isGatewayKind(block.kind)) {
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
  if (kind === "loop_gateway") {
    const role =
      edge.loopRole ?? existing?.role ?? (index === 0 ? "repeat" : "exit");
    return {
      target: targetIdentifier(edge.to),
      condition: edge.condition ?? existing?.condition,
      default: edge.default ?? existing?.default ?? role === "exit",
      annotation: edge.annotation ?? existing?.annotation,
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
  if (isGatewayKind(step.kind)) {
    return (step.routes ?? []).map((route) => ({
      from: stepID(step.name),
      to: stepID(route.target),
      label: routeLabel(step.kind, route),
      condition: route.condition,
      default: route.default,
      annotation: route.annotation,
      loopRole: route.role,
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
  if (kind === "loop_gateway" && route.role) {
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
  if (kind === "loop_gateway") {
    const hasRepeat = current.some((edge) => edge.loopRole === "repeat");
    return {
      id: edgeID(from, to, current.length, true),
      from,
      to,
      default: !hasRepeat,
      loopRole: hasRepeat ? "exit" : "repeat",
      label: hasRepeat ? "exit" : "repeat",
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

function firstReceiverReference(
  document: OrqDocument | null,
  flowName: string,
) {
  return (
    document?.flows?.find((flow) => flow.name === flowName)?.receiver ??
    document?.receivers?.[0]?.name ??
    ""
  );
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
    case "exclusive_gateway":
      return "exclusive";
    case "loop_gateway":
      return "loop";
    case "parallel_gateway":
      return "parallel";
    case "inclusive_gateway":
      return "inclusive";
    case "choose":
      return "choose";
    case "fork":
      return "fork";
    case "join":
      return "join";
    case "race":
      return "race";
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
    kind === "race"
  );
}
