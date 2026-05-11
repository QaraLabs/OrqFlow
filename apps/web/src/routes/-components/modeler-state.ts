import type { ValidationIssue, WorkflowBlock, WorkflowDoc } from "./types";

import { autoLayout, snap } from "./flow-layout";

export type ModelerState = {
  workflowPath: string;
  sourceHash: string;
  sourceUpdatedAt: string;
  valid: boolean;
  issues?: ValidationIssue[];
  definition: WorkflowDoc;
};

export type ModelerDraftState = {
  blocks: WorkflowBlock[];
  dirty: boolean;
  baseHash: string;
  selectedBlockId: string;
  conflict: string;
};

export type ModelerDraftAction =
  | { type: "remote"; state?: ModelerState }
  | { type: "saved"; state: ModelerState }
  | { type: "move-block"; blockId: string; position: { x: number; y: number } }
  | { type: "auto-layout" }
  | { type: "reload"; state?: ModelerState }
  | { type: "select-block"; blockId: string }
  | { type: "save-failed"; message: string };

export const MODEL_SOURCE_CONFLICT_MESSAGE =
  "Workflow changed on disk. Reload before saving to avoid overwriting another edit.";

export const initialModelerDraftState: ModelerDraftState = {
  blocks: [],
  dirty: false,
  baseHash: "",
  selectedBlockId: "",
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
        return stateFromRemote(action.state, current.selectedBlockId);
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
      return stateFromRemote(action.state, current.selectedBlockId);
    case "move-block":
      return {
        ...current,
        dirty: true,
        blocks: current.blocks.map((block) =>
          block.id === action.blockId
            ? {
                ...block,
                layout: { x: action.position.x, y: action.position.y },
              }
            : block,
        ),
      };
    case "auto-layout": {
      const positions = autoLayout(current.blocks);
      return {
        ...current,
        dirty: true,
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
      };
    }
    case "reload":
      return action.state
        ? stateFromRemote(action.state, current.selectedBlockId)
        : initialModelerDraftState;
    case "select-block":
      return { ...current, selectedBlockId: action.blockId };
    case "save-failed":
      return { ...current, conflict: action.message };
  }
}

function stateFromRemote(
  state: ModelerState,
  selectedBlockId: string,
): ModelerDraftState {
  return {
    blocks: state.definition.blocks,
    dirty: false,
    baseHash: state.sourceHash,
    selectedBlockId,
    conflict: "",
  };
}
