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
