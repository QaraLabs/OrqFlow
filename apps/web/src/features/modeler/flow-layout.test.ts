import { describe, expect, it } from "vitest";

import { autoLayout } from "./flow-layout";
import type { WorkflowBlock } from "./types";

describe("flow layout", () => {
  it("terminates when workflow edges contain a cycle", () => {
    const blocks: WorkflowBlock[] = [
      {
        id: "start",
        title: "Start",
        kind: "start",
        outgoing: [{ id: "start-to-loop", from: "start", to: "loop" }],
      },
      {
        id: "loop",
        title: "Loop",
        kind: "loop_gateway",
        outgoing: [
          { id: "loop-repeat", from: "loop", to: "worker" },
          { id: "loop-exit", from: "loop", to: "finish" },
        ],
      },
      {
        id: "worker",
        title: "Worker",
        kind: "cube",
        outgoing: [{ id: "worker-to-loop", from: "worker", to: "loop" }],
      },
      { id: "finish", title: "Finish", kind: "finish" },
    ];

    expect([...autoLayout(blocks).keys()]).toEqual([
      "start",
      "loop",
      "worker",
      "finish",
    ]);
  });
});
