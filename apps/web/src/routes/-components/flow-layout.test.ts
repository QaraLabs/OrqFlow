import { describe, expect, it } from "vitest";

import type { WorkflowBlock } from "./types";

import { autoLayout, layoutBlocks, routeEdges } from "./flow-layout";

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

  it("routes backward loop repeat edges above the main lane", () => {
    const blocks: WorkflowBlock[] = [
      {
        id: "price",
        title: "PriceOrder",
        kind: "cube",
        layout: { x: 1040, y: 0 },
        outgoing: [
          {
            id: "price-to-loop",
            from: "price",
            to: "reprice-loop",
            annotation: "Pricing result may request a reprice",
          },
        ],
      },
      {
        id: "reprice-loop",
        title: "Reprice Loop",
        kind: "loop_gateway",
        layout: { x: 1560, y: 0 },
        outgoing: [
          {
            id: "loop-repeat",
            from: "reprice-loop",
            to: "price",
            annotation: "Re-run pricing while order status requests it",
            loopRole: "repeat",
          },
          {
            id: "loop-exit",
            from: "reprice-loop",
            to: "done",
            annotation: "Accepted price continues through routing",
            loopRole: "exit",
          },
        ],
      },
      {
        id: "done",
        title: "Done",
        kind: "finish",
        layout: { x: 2080, y: 0 },
      },
    ];

    const nodes = layoutBlocks(blocks);
    const edges = routeEdges(nodes);
    const price = nodes.find((node) => node.block.id === "price");
    const loop = nodes.find((node) => node.block.id === "reprice-loop");
    const repeat = edges.find((edge) => edge.id === "loop-repeat");

    expect(price).toBeDefined();
    expect(loop).toBeDefined();
    expect(repeat).toBeDefined();
    expect(repeat?.labelY).toBeLessThan(price?.y ?? 0);
    expect(repeat?.annotationY).toBeLessThan(price?.y ?? 0);
    expect(repeat?.annotationX).toBeGreaterThan(
      (price?.x ?? 0) + (price?.width ?? 0),
    );
    expect(repeat?.annotationX).toBeLessThan(loop?.x ?? 0);
    expect(repeat?.path).toContain(" -72");
  });

  it("fans outgoing branch handles across different node sides", () => {
    const blocks: WorkflowBlock[] = [
      {
        id: "route",
        title: "Route Order",
        kind: "exclusive_gateway",
        layout: { x: 0, y: 100 },
        outgoing: [
          {
            id: "route-to-timer",
            from: "route",
            to: "timer",
          },
          {
            id: "route-to-auto",
            from: "route",
            to: "auto",
          },
          {
            id: "route-to-skip",
            from: "route",
            to: "skip",
          },
        ],
      },
      {
        id: "timer",
        title: "Timer",
        kind: "timer",
        layout: { x: 360, y: -40 },
      },
      {
        id: "auto",
        title: "Auto Approve",
        kind: "task",
        layout: { x: 360, y: 100 },
      },
      {
        id: "skip",
        title: "Skip Notify",
        kind: "exclusive_gateway",
        layout: { x: 360, y: 260 },
      },
    ];

    const edges = routeEdges(layoutBlocks(blocks));

    expect(edges.map((edge) => [edge.id, edge.sourceHandle.side])).toEqual([
      ["route-to-timer", "top"],
      ["route-to-auto", "right"],
      ["route-to-skip", "bottom"],
    ]);
    expect(edges.map((edge) => [edge.id, edge.targetHandle.side])).toEqual([
      ["route-to-timer", "left"],
      ["route-to-auto", "left"],
      ["route-to-skip", "left"],
    ]);
  });
});
