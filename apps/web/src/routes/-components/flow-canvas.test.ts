import { describe, expect, it } from "vitest";

import type { RoutedHandle } from "./flow-layout";

import { mergeNodeHandles } from "./flow-canvas";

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
