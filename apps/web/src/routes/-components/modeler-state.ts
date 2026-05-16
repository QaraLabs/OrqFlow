import type { ValidationIssue, WorkflowBlock, WorkflowDoc } from "./types";

import { layoutBlocks, snap } from "./flow-layout";

export type ModelerState = {
  workflowPath: string;
  sourceHash: string;
  sourceUpdatedAt: string;
  valid: boolean;
  issues?: ValidationIssue[];
  definition: WorkflowDoc;
  sourceContent?: string;
  browserManaged?: boolean;
};

export type ModelerDraftState = {
  blocks: WorkflowBlock[];
  baseBlocks: WorkflowBlock[];
  undoBlocks: WorkflowBlock[][];
  redoBlocks: WorkflowBlock[][];
  dirty: boolean;
  baseHash: string;
  selectedBlockId: string;
  selectedEdgeId: string;
  conflict: string;
};

export type ModelerDraftAction =
  | { type: "remote"; state?: ModelerState }
  | { type: "saved"; state: ModelerState }
  | { type: "move-block"; blockId: string; position: { x: number; y: number } }
  | { type: "begin-local-edit" }
  | { type: "auto-layout" }
  | { type: "undo" }
  | { type: "redo" }
  | { type: "reload"; state?: ModelerState }
  | { type: "select-block"; blockId: string }
  | { type: "select-edge"; edgeId: string }
  | { type: "update-edge-annotation"; edgeId: string; annotation: string }
  | { type: "save-failed"; message: string };

export const MODEL_SOURCE_CONFLICT_MESSAGE =
  "Workflow changed on disk. Reload before saving to avoid overwriting another edit.";

export const initialModelerDraftState: ModelerDraftState = {
  blocks: [],
  baseBlocks: [],
  undoBlocks: [],
  redoBlocks: [],
  dirty: false,
  baseHash: "",
  selectedBlockId: "",
  selectedEdgeId: "",
  conflict: "",
};

export function modelerDraftReducer(
  current: ModelerDraftState,
  action: ModelerDraftAction,
): ModelerDraftState {
  switch (action.type) {
    case "remote":
      if (!action.state) {
        return current;
      }
      if (!current.dirty) {
        return stateFromRemote(
          action.state,
          current.selectedBlockId,
          current.selectedEdgeId,
        );
      }
      if (
        action.state.sourceHash &&
        current.baseHash &&
        action.state.sourceHash !== current.baseHash
      ) {
        return { ...current, conflict: MODEL_SOURCE_CONFLICT_MESSAGE };
      }
      return current;
    case "saved":
      return stateFromRemote(
        action.state,
        current.selectedBlockId,
        current.selectedEdgeId,
      );
    case "move-block":
      return pushBlockEdit(current, {
        ...current,
        blocks: current.blocks.map((block) =>
          block.id === action.blockId
            ? {
                ...block,
                layout: { x: action.position.x, y: action.position.y },
              }
            : block,
        ),
      });
    case "begin-local-edit":
      return { ...current, dirty: true };
    case "auto-layout": {
      const positions = canonicalLayoutPositions(current.blocks);
      return pushBlockEdit(current, {
        ...current,
        blocks: current.blocks.map((block) => {
          const position = positions.get(block.id);
          if (!position) {
            return block;
          }
          return {
            ...block,
            layout: { x: snap(position.x), y: snap(position.y) },
          };
        }),
      });
    }
    case "undo": {
      if (current.undoBlocks.length === 0) {
        return current;
      }
      const blocks = current.undoBlocks[current.undoBlocks.length - 1];
      return {
        ...current,
        blocks,
        undoBlocks: current.undoBlocks.slice(0, -1),
        redoBlocks: [current.blocks, ...current.redoBlocks],
        dirty: blocksChanged(blocks, current.baseBlocks),
      };
    }
    case "redo": {
      if (current.redoBlocks.length === 0) {
        return current;
      }
      const blocks = current.redoBlocks[0];
      return {
        ...current,
        blocks,
        undoBlocks: [...current.undoBlocks, current.blocks],
        redoBlocks: current.redoBlocks.slice(1),
        dirty: blocksChanged(blocks, current.baseBlocks),
      };
    }
    case "reload":
      return action.state
        ? stateFromRemote(
            action.state,
            current.selectedBlockId,
            current.selectedEdgeId,
          )
        : initialModelerDraftState;
    case "select-block":
      return {
        ...current,
        selectedBlockId: action.blockId,
        selectedEdgeId: "",
      };
    case "select-edge":
      return { ...current, selectedBlockId: "", selectedEdgeId: action.edgeId };
    case "update-edge-annotation":
      return pushBlockEdit(current, {
        ...current,
        blocks: current.blocks.map((block) => {
          if (!block.outgoing?.some((edge) => edge.id === action.edgeId)) {
            return block;
          }
          return {
            ...block,
            outgoing: block.outgoing.map((edge) =>
              edge.id === action.edgeId
                ? {
                    ...edge,
                    annotation: action.annotation.trim() || undefined,
                  }
                : edge,
            ),
          };
        }),
      });
    case "save-failed":
      return { ...current, conflict: action.message };
  }
}

function stateFromRemote(
  state: ModelerState,
  selectedBlockId: string,
  selectedEdgeId = "",
): ModelerDraftState {
  return {
    blocks: state.definition.blocks,
    baseBlocks: state.definition.blocks,
    undoBlocks: [],
    redoBlocks: [],
    dirty: false,
    baseHash: state.sourceHash,
    selectedBlockId,
    selectedEdgeId,
    conflict: "",
  };
}

function pushBlockEdit(
  previous: ModelerDraftState,
  next: ModelerDraftState,
): ModelerDraftState {
  if (!blocksChanged(previous.blocks, next.blocks)) {
    return {
      ...next,
      dirty: blocksChanged(next.blocks, next.baseBlocks),
    };
  }
  return {
    ...next,
    undoBlocks: [...previous.undoBlocks, previous.blocks],
    redoBlocks: [],
    dirty: blocksChanged(next.blocks, next.baseBlocks),
  };
}

function blocksChanged(a: WorkflowBlock[], b: WorkflowBlock[]) {
  return (
    JSON.stringify(normalizeBlocks(a)) !== JSON.stringify(normalizeBlocks(b))
  );
}

function normalizeBlocks(blocks: WorkflowBlock[]) {
  const canonicalPositions = canonicalLayoutPositions(blocks);
  return blocks.map((block) => {
    const canonicalPosition = canonicalPositions.get(block.id);
    const normalizedLayout =
      block.layout &&
      canonicalPosition &&
      block.layout.x === canonicalPosition.x &&
      block.layout.y === canonicalPosition.y
        ? undefined
        : block.layout;
    const normalizedOutgoing = block.outgoing?.map((edge) => ({
      ...edge,
      annotation: edge.annotation?.trim() || undefined,
    }));
    return {
      ...block,
      layout: normalizedLayout,
      outgoing: normalizedOutgoing,
    };
  });
}

export function canonicalLayoutPositions(blocks: WorkflowBlock[]) {
  return new Map(
    layoutBlocks(
      blocks.map((block) => ({
        ...block,
        layout: undefined,
      })),
    ).map(
      (node) => [node.block.id, { x: snap(node.x), y: snap(node.y) }] as const,
    ),
  );
}

export function resolvedLayoutBlocks(blocks: WorkflowBlock[]) {
  const canonicalPositions = canonicalLayoutPositions(blocks);
  return blocks.map((block) => ({
    blockId: block.id,
    x: block.layout?.x ?? canonicalPositions.get(block.id)?.x ?? 0,
    y: block.layout?.y ?? canonicalPositions.get(block.id)?.y ?? 0,
  }));
}
