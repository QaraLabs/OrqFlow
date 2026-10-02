export type ModelerPosition = {
  x: number;
  y: number;
  width: number;
  height: number;
};

export type ModelerEdge = Record<string, unknown> & {
  id: string;
  from: string;
  to: string;
  label?: string;
  condition?: string;
  default?: boolean;
  loopRole?: string;
  arrivalId?: string;
  waitTopic?: string;
  duration?: string;
};

export type ModelerBlock = Record<string, unknown> & {
  id: string;
  title: string;
  kind: string;
  parentId?: string;
  childStart?: string;
  sourceKind?: string;
  position?: ModelerPosition;
  outgoing?: ModelerEdge[];
  topic?: string;
  duration?: string;
};

export type ModelerDefinition = Record<string, unknown> & {
  schemaVersion: string;
  semantics: string;
  name: string;
  entry: Record<string, unknown>;
  blocks: ModelerBlock[];
  scopes?: Array<Record<string, unknown> & { id: string; blocks: string[] }>;
};

export function createBlankDefinition(): ModelerDefinition {
  return {
    schemaVersion: "orqflow/v1",
    semantics: "bpmn",
    name: "NewWorkflow",
    entry: { schema: { type: "object" } },
    blocks: [
      {
        id: "start",
        title: "Start",
        kind: "start",
        input: {},
        position: { x: 100, y: 140, width: 136, height: 72 },
        outgoing: [{ id: "start-to-end", from: "start", to: "end" }],
      },
      {
        id: "end",
        title: "End",
        kind: "end",
        endStatus: "token",
        input: {},
        position: { x: 440, y: 140, width: 136, height: 72 },
      },
    ],
  };
}

export function parseModelerDefinition(source: string): ModelerDefinition {
  const parsed: unknown = JSON.parse(source);
  if (!isRecord(parsed) || !Array.isArray(parsed.blocks)) {
    throw new Error("Workflow JSON must be an object with a blocks array.");
  }
  if (typeof parsed.name !== "string" || !parsed.name.trim()) {
    throw new Error("Workflow JSON must include a non-empty name.");
  }
  const ids = new Set<string>();
  for (const [index, block] of parsed.blocks.entries()) {
    if (
      !isRecord(block) ||
      typeof block.id !== "string" ||
      typeof block.kind !== "string"
    ) {
      throw new Error(
        `Block ${index + 1} must include string id and kind fields.`,
      );
    }
    if (ids.has(block.id)) throw new Error(`Duplicate block ID: ${block.id}`);
    ids.add(block.id);
  }
  return parsed as ModelerDefinition;
}

export function addBlock(
  definition: ModelerDefinition,
  block: ModelerBlock,
): ModelerDefinition {
  return { ...definition, blocks: [...definition.blocks, block] };
}

export function updateBlock(
  definition: ModelerDefinition,
  blockID: string,
  patch: Record<string, unknown>,
): ModelerDefinition {
  return {
    ...definition,
    blocks: definition.blocks.map((block) =>
      block.id === blockID ? { ...block, ...patch } : block,
    ),
  };
}

export function updateBlockPosition(
  definition: ModelerDefinition,
  blockID: string,
  position: { x: number; y: number },
): ModelerDefinition {
  return {
    ...definition,
    blocks: definition.blocks.map((block) => {
      if (block.id !== blockID) return block;
      const existing = block.position;
      return {
        ...block,
        position: {
          x: position.x,
          y: position.y,
          width: existing?.width ?? 184,
          height: existing?.height ?? 82,
        },
      };
    }),
  };
}

export function updateEdge(
  definition: ModelerDefinition,
  edgeID: string,
  patch: Record<string, unknown>,
): ModelerDefinition {
  return {
    ...definition,
    blocks: definition.blocks.map((block) => ({
      ...block,
      outgoing: block.outgoing?.map((edge) =>
        edge.id === edgeID ? { ...edge, ...patch } : edge,
      ),
    })),
  };
}

export function connectBlocks(
  definition: ModelerDefinition,
  source: string,
  target: string,
  edgeID: string,
): ModelerDefinition {
  if (
    !definition.blocks.some((block) => block.id === source) ||
    !definition.blocks.some((block) => block.id === target)
  ) {
    return definition;
  }
  if (
    definition.blocks.some((block) =>
      block.outgoing?.some((edge) => edge.id === edgeID),
    )
  ) {
    return definition;
  }
  return {
    ...definition,
    blocks: definition.blocks.map((block) =>
      block.id === source
        ? {
            ...block,
            outgoing: [
              ...(block.outgoing ?? []),
              { id: edgeID, from: source, to: target },
            ],
          }
        : block,
    ),
  };
}

export function deleteEdge(
  definition: ModelerDefinition,
  edgeID: string,
): ModelerDefinition {
  return {
    ...definition,
    blocks: definition.blocks.map((block) => ({
      ...block,
      outgoing: block.outgoing?.filter((edge) => edge.id !== edgeID),
    })),
  };
}

export function deleteBlock(
  definition: ModelerDefinition,
  blockID: string,
): ModelerDefinition {
  if (
    definition.blocks.find((block) => block.id === blockID)?.kind === "start"
  ) {
    return definition;
  }
  const deleted = new Set([blockID]);
  let added = true;
  while (added) {
    added = false;
    for (const block of definition.blocks) {
      if (
        block.parentId &&
        deleted.has(block.parentId) &&
        !deleted.has(block.id)
      ) {
        deleted.add(block.id);
        added = true;
      }
    }
  }
  return {
    ...definition,
    blocks: definition.blocks
      .filter((block) => !deleted.has(block.id))
      .map((block) => ({
        ...block,
        outgoing: block.outgoing?.filter((edge) => !deleted.has(edge.to)),
      })),
    scopes: definition.scopes
      ?.filter((scope) => !deleted.has(String(scope.activityId ?? "")))
      .map((scope) => ({
        ...scope,
        blocks: Array.isArray(scope.blocks)
          ? scope.blocks.filter((id) => !deleted.has(id))
          : scope.blocks,
        interrupts: Array.isArray(scope.interrupts)
          ? (scope.interrupts as Array<Record<string, unknown>>).filter(
              (interrupt) => !deleted.has(String(interrupt.target ?? "")),
            )
          : scope.interrupts,
      })),
  };
}

export function exportModelerDefinition(definition: ModelerDefinition): string {
  return `${JSON.stringify(definition, null, 2)}\n`;
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return value !== null && typeof value === "object" && !Array.isArray(value);
}
