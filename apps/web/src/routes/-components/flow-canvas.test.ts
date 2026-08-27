import { describe, expect, it } from "vitest";

import { nodeHandles, withScopeInterruptEdges } from "./flow-canvas";

describe("FlowCanvas node handle metadata", () => {
  it("exports React Flow handle bounds for controlled nodes", () => {
    expect(
      nodeHandles(256, 210, false, [
        {
          id: "source-review",
          type: "source",
          side: "right",
          offset: 20,
        },
        {
          id: "target-review",
          type: "target",
          side: "left",
          offset: -20,
        },
      ]),
    ).toEqual([
      {
        id: "source-review",
        type: "source",
        position: "right",
        width: 12,
        height: 12,
        x: 250,
        y: 119,
      },
      {
        id: "target-review",
        type: "target",
        position: "left",
        width: 12,
        height: 12,
        x: -6,
        y: 79,
      },
    ]);
  });

  it("renders scope interrupts as visible workflow edges", () => {
    const blocks = withScopeInterruptEdges(
      [
        { id: "review", title: "Review", kind: "receive" },
        { id: "expired", title: "Expired", kind: "finish" },
        { id: "rejected", title: "Rejected", kind: "finish" },
      ],
      [
        {
          id: "decision",
          blocks: ["review"],
          interrupts: [
            { id: "timeout", target: "expired", duration: "P10D" },
            {
              id: "rejection",
              target: "rejected",
              condition: "rejected == true",
            },
          ],
        },
      ],
    );

    expect(blocks[0]?.outgoing).toEqual([
      expect.objectContaining({ to: "expired", label: "after P10D" }),
      expect.objectContaining({
        to: "rejected",
        label: "when rejected == true",
      }),
    ]);
  });
});
