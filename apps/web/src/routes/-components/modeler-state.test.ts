import { describe, expect, it } from "vitest";

import type { ModelerState } from "./modeler-state";

import {
  MODEL_SOURCE_CONFLICT_MESSAGE,
  initialModelerDraftState,
  modelerDraftReducer,
} from "./modeler-state";

function remote(sourceHash: string): ModelerState {
  return {
    workflowPath: "workflow.orq",
    sourceHash,
    sourceUpdatedAt: "2026-05-08T00:00:00Z",
    valid: true,
    definition: {
      name: "orders",
      blocks: [{ id: "start", title: "Start", kind: "start" }],
    },
  };
}

describe("modeler draft reducer", () => {
  it("loads remote blocks when the local draft is clean", () => {
    const state = modelerDraftReducer(initialModelerDraftState, {
      type: "remote",
      state: remote("hash_a"),
    });

    expect(state).toMatchObject({
      dirty: false,
      baseHash: "hash_a",
      conflict: "",
    });
    expect(state.blocks).toHaveLength(1);
  });

  it("keeps dirty local layout and flags source conflicts", () => {
    const loaded = modelerDraftReducer(initialModelerDraftState, {
      type: "remote",
      state: remote("hash_a"),
    });
    const dirty = modelerDraftReducer(loaded, {
      type: "move-block",
      blockId: "start",
      position: { x: 44, y: 66 },
    });
    const conflicted = modelerDraftReducer(dirty, {
      type: "remote",
      state: remote("hash_b"),
    });

    expect(conflicted.dirty).toBe(true);
    expect(conflicted.blocks[0].layout).toEqual({ x: 44, y: 66 });
    expect(conflicted.conflict).toBe(MODEL_SOURCE_CONFLICT_MESSAGE);
  });

  it("marks the draft dirty before drag commits so polling cannot reset it", () => {
    const loaded = modelerDraftReducer(initialModelerDraftState, {
      type: "remote",
      state: remote("hash_a"),
    });
    const editing = modelerDraftReducer(loaded, { type: "begin-local-edit" });
    const polled = modelerDraftReducer(editing, {
      type: "remote",
      state: remote("hash_a"),
    });

    expect(polled.dirty).toBe(true);
    expect(polled.baseHash).toBe("hash_a");
  });

  it("edits an edge annotation without selecting a block", () => {
    const loaded = modelerDraftReducer(initialModelerDraftState, {
      type: "remote",
      state: {
        ...remote("hash_a"),
        definition: {
          name: "orders",
          blocks: [
            {
              id: "start",
              title: "Start",
              kind: "start",
              outgoing: [{ id: "start->finish", from: "start", to: "finish" }],
            },
            { id: "finish", title: "Finish", kind: "finish" },
          ],
        },
      },
    });
    const selected = modelerDraftReducer(loaded, {
      type: "select-edge",
      edgeId: "start->finish",
    });
    const edited = modelerDraftReducer(selected, {
      type: "update-edge-annotation",
      edgeId: "start->finish",
      annotation: "Happy path",
    });

    expect(edited.selectedBlockId).toBe("");
    expect(edited.selectedEdgeId).toBe("start->finish");
    expect(edited.dirty).toBe(true);
    expect(edited.blocks[0].outgoing?.[0].annotation).toBe("Happy path");
  });

  it("undoes and redoes local changes before save", () => {
    const loaded = modelerDraftReducer(initialModelerDraftState, {
      type: "remote",
      state: remote("hash_a"),
    });
    const moved = modelerDraftReducer(loaded, {
      type: "move-block",
      blockId: "start",
      position: { x: 44, y: 66 },
    });
    const undone = modelerDraftReducer(moved, { type: "undo" });
    const redone = modelerDraftReducer(undone, { type: "redo" });

    expect(moved.dirty).toBe(true);
    expect(moved.undoBlocks).toHaveLength(1);
    expect(undone.dirty).toBe(false);
    expect(undone.blocks[0].layout).toBeUndefined();
    expect(undone.redoBlocks).toHaveLength(1);
    expect(redone.dirty).toBe(true);
    expect(redone.blocks[0].layout).toEqual({ x: 44, y: 66 });
  });

  it("clears local history after save", () => {
    const loaded = modelerDraftReducer(initialModelerDraftState, {
      type: "remote",
      state: remote("hash_a"),
    });
    const moved = modelerDraftReducer(loaded, {
      type: "move-block",
      blockId: "start",
      position: { x: 44, y: 66 },
    });
    const saved = modelerDraftReducer(moved, {
      type: "saved",
      state: {
        ...remote("hash_b"),
        definition: {
          name: "orders",
          blocks: moved.blocks,
        },
      },
    });

    expect(saved.dirty).toBe(false);
    expect(saved.baseBlocks[0].layout).toEqual({ x: 44, y: 66 });
    expect(saved.undoBlocks).toHaveLength(0);
    expect(saved.redoBlocks).toHaveLength(0);
  });

  it("reloads from remote after a conflict", () => {
    const dirty = {
      ...initialModelerDraftState,
      dirty: true,
      baseHash: "hash_a",
      conflict: MODEL_SOURCE_CONFLICT_MESSAGE,
    };

    expect(
      modelerDraftReducer(dirty, { type: "reload", state: remote("hash_b") }),
    ).toMatchObject({
      dirty: false,
      baseHash: "hash_b",
      conflict: "",
    });
  });
});
