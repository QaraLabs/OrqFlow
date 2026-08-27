import { describe, expect, it } from "vitest";

import { nodeHandles } from "./flow-canvas";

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
});
