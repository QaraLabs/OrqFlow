import { describe, expect, it } from "vitest";

import type { RoutedHandle } from "./flow-layout";

import {
  mergeNodeHandles,
  nodeDragPositionChanges,
  nodeHandles,
} from "./flow-canvas";

describe("FlowCanvas handles", () => {
  it("uses routed handles when that handle side already has graph edges", () => {
    const incomingHandle: RoutedHandle = {
      id: "target-review",
      side: "left",
      offset: 0,
    };
    const defaultInputHandle: RoutedHandle = {
      id: "target-review-default",
      side: "left",
      offset: 0,
    };

    expect(mergeNodeHandles([incomingHandle], [defaultInputHandle])).toEqual([
      incomingHandle,
    ]);
  });

  it("adds a default handle when that handle side has no graph edges yet", () => {
    const defaultOutputHandle: RoutedHandle = {
      id: "source-review",
      side: "right",
      offset: 0,
    };

    expect(mergeNodeHandles([], [defaultOutputHandle])).toEqual([
      defaultOutputHandle,
    ]);
  });

  it("does not add a default handle when terminal blocks have none", () => {
    const incomingHandle: RoutedHandle = {
      id: "target-done",
      side: "left",
      offset: 0,
    };

    expect(mergeNodeHandles([incomingHandle], [])).toEqual([incomingHandle]);
  });
});

describe("FlowCanvas node changes", () => {
  it("keeps only React Flow position changes for live dragging", () => {
    expect(
      nodeDragPositionChanges([
        { id: "review", type: "select" },
        { id: "charge-card", type: "position", position: { x: 176, y: 264 } },
        { id: "receipt", type: "remove" },
      ]),
    ).toEqual([
      {
        blockId: "charge-card",
        position: { x: 176, y: 264 },
      },
    ]);
  });

  it("ignores position changes without coordinates", () => {
    expect(
      nodeDragPositionChanges([{ id: "review", type: "position" }]),
    ).toEqual([]);
  });
});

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
