import { describe, expect, it } from "vitest";

import type { ModelerState } from "./modeler-state";
import type { WorkflowBlock } from "./types";

import {
  MODEL_SOURCE_CONFLICT_MESSAGE,
  canonicalLayoutPositions,
  initialModelerDraftState,
  modelerDraftReducer,
  resolvedLayoutBlocks,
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

  it("clears dirty when a block returns to its implicit auto-layout position", () => {
    const loaded = modelerDraftReducer(initialModelerDraftState, {
      type: "remote",
      state: remote("hash_a"),
    });
    const moved = modelerDraftReducer(loaded, {
      type: "move-block",
      blockId: "start",
      position: { x: 44, y: 66 },
    });
    const restored = modelerDraftReducer(moved, {
      type: "move-block",
      blockId: "start",
      position: { x: 132, y: 132 },
    });

    expect(restored.dirty).toBe(false);
  });

  it("keeps auto layout idempotent after saving canonical layout positions", () => {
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
              outgoing: [
                {
                  id: "start->review-note",
                  from: "start",
                  to: "review-note",
                  annotation: "entry",
                },
              ],
            },
            {
              id: "review-note",
              title: "Review Note",
              kind: "task",
              outgoing: [
                {
                  id: "review-note->finish-route",
                  from: "review-note",
                  to: "finish-route",
                  annotation: "Ready to finish",
                },
              ],
            },
            {
              id: "finish-route",
              title: "Finish Route",
              kind: "exclusive_gateway",
              outgoing: [
                {
                  id: "finish-route->done",
                  from: "finish-route",
                  to: "done",
                  annotation: "Done path",
                },
                {
                  id: "finish-route->impossible",
                  from: "finish-route",
                  to: "impossible",
                  annotation: "Fallback path",
                  default: true,
                },
              ],
            },
            { id: "done", title: "Done", kind: "finish" },
            { id: "impossible", title: "Impossible", kind: "kill" },
          ],
        },
      },
    });
    const firstAutoLayout = modelerDraftReducer(loaded, {
      type: "auto-layout",
    });
    const saved = modelerDraftReducer(firstAutoLayout, {
      type: "saved",
      state: {
        ...remote("hash_b"),
        definition: {
          name: "orders",
          blocks: firstAutoLayout.blocks,
        },
      },
    });
    const secondAutoLayout = modelerDraftReducer(saved, {
      type: "auto-layout",
    });

    expect(secondAutoLayout.dirty).toBe(false);
  });

  it("resolves save layout blocks from explicit positions without re-running layout drift", () => {
    const blocks: WorkflowBlock[] = [
      {
        id: "start",
        title: "Start",
        kind: "start",
        layout: { x: 132, y: 132 },
        outgoing: [{ id: "start->task", from: "start", to: "task" }],
      },
      {
        id: "task",
        title: "Task",
        kind: "task",
        layout: { x: 704, y: 132 },
        outgoing: [{ id: "task->done", from: "task", to: "done" }],
      },
      {
        id: "done",
        title: "Done",
        kind: "finish",
        layout: { x: 1298, y: 132 },
      },
    ];

    expect(resolvedLayoutBlocks(blocks)).toEqual([
      { blockId: "start", x: 132, y: 132 },
      { blockId: "task", x: 704, y: 132 },
      { blockId: "done", x: 1298, y: 132 },
    ]);
  });

  it("uses canonical layout positions when blocks have no explicit layout", () => {
    const blocks: WorkflowBlock[] = [
      {
        id: "start",
        title: "Start",
        kind: "start",
        outgoing: [{ id: "start->task", from: "start", to: "task" }],
      },
      {
        id: "task",
        title: "Task",
        kind: "task",
        outgoing: [{ id: "task->done", from: "task", to: "done" }],
      },
      {
        id: "done",
        title: "Done",
        kind: "finish",
      },
    ];

    const canonical = canonicalLayoutPositions(blocks);
    expect(resolvedLayoutBlocks(blocks)).toEqual([
      {
        blockId: "start",
        x: canonical.get("start")?.x,
        y: canonical.get("start")?.y,
      },
      {
        blockId: "task",
        x: canonical.get("task")?.x,
        y: canonical.get("task")?.y,
      },
      {
        blockId: "done",
        x: canonical.get("done")?.x,
        y: canonical.get("done")?.y,
      },
    ]);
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
