import { describe, expect, it } from "vitest";

import type { WorkflowBlock } from "./types";

import { autoLayout, layoutBlocks, nodeSize, routeEdges } from "./flow-layout";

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

  it("keeps simple same-lane transitions straight", () => {
    const blocks: WorkflowBlock[] = [
      {
        id: "validate-v2",
        title: "ValidateOrderV2",
        kind: "cube",
        layout: { x: 520, y: 0 },
        outgoing: [
          {
            id: "validate-v2-to-price",
            from: "validate-v2",
            to: "price",
          },
        ],
      },
      {
        id: "price",
        title: "PriceOrder",
        kind: "cube",
        layout: { x: 1040, y: 0 },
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
            loopRole: "repeat",
          },
        ],
      },
    ];

    const edge = routeEdges(layoutBlocks(blocks)).find(
      (item) => item.id === "validate-v2-to-price",
    );

    expect(edge?.path).toBe("M 776 105 L 1040 105");
  });

  it("expands detail cards so retry metadata stays inside the node", () => {
    expect(
      nodeSize({
        id: "price",
        title: "PriceOrder",
        kind: "service",
        description: "Cube steps.PriceOrder",
        topic: "steps-price-order",
        backend: "pricing",
        retry: { maxAttempts: 3, backoff: "1s" },
      }).height,
    ).toBeGreaterThan(nodeSize("service").height);
  });

  it("keeps gateway handles on diamond corners", () => {
    const blocks: WorkflowBlock[] = [
      {
        id: "loop",
        title: "Loop",
        kind: "loop_gateway",
        layout: { x: 520, y: 100 },
        outgoing: [
          {
            id: "loop-repeat",
            from: "loop",
            to: "price",
            loopRole: "repeat",
          },
        ],
      },
      {
        id: "price",
        title: "Price",
        kind: "service",
        layout: { x: 0, y: 100 },
      },
    ];

    const repeat = routeEdges(layoutBlocks(blocks)).find(
      (edge) => edge.id === "loop-repeat",
    );

    expect(repeat?.sourceHandle).toEqual(
      expect.objectContaining({ side: "top", offset: 0 }),
    );
    expect(repeat?.path).toMatch(/^M 564 82 L 564 28 L 128 28 L 128 100$/);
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
    expect(edges.map((edge) => edge.sourceHandle.offset)).toEqual([0, 0, 0]);
    expect(edges.map((edge) => edge.annotationY)).toEqual([58, 156, 254]);
  });

  it("routes middle gateway branches from the horizontal side to avoid overlap", () => {
    const blocks: WorkflowBlock[] = [
      {
        id: "optional-notify",
        title: "Optional Notify",
        kind: "inclusive_gateway",
        layout: { x: 0, y: 100 },
        outgoing: [
          {
            id: "optional-notify-to-send-notification",
            from: "optional-notify",
            to: "send-notification",
          },
          {
            id: "optional-notify-to-loyalty-note",
            from: "optional-notify",
            to: "loyalty-note",
          },
          {
            id: "optional-notify-to-no-optional-notify",
            from: "optional-notify",
            to: "no-optional-notify",
          },
        ],
      },
      {
        id: "send-notification",
        title: "Send Notification",
        kind: "task",
        layout: { x: 520, y: -20 },
      },
      {
        id: "loyalty-note",
        title: "Loyalty Note",
        kind: "task",
        layout: { x: 520, y: 160 },
      },
      {
        id: "no-optional-notify",
        title: "No Optional Notify",
        kind: "kill",
        layout: { x: 520, y: 320 },
      },
    ];

    const edges = routeEdges(layoutBlocks(blocks));

    expect(edges.map((edge) => [edge.id, edge.sourceHandle.side])).toEqual([
      ["optional-notify-to-send-notification", "top"],
      ["optional-notify-to-loyalty-note", "right"],
      ["optional-notify-to-no-optional-notify", "bottom"],
    ]);
  });

  it("keeps final branch annotations out of compact source and target nodes", () => {
    const blocks: WorkflowBlock[] = [
      {
        id: "finish-route",
        title: "Finish Route",
        kind: "exclusive_gateway",
        layout: { x: 4160, y: -90 },
        outgoing: [
          {
            id: "finish-route-to-done",
            from: "finish-route",
            to: "done",
            annotation: "Valid customer reaches global finish",
          },
          {
            id: "finish-route-to-impossible",
            from: "finish-route",
            to: "impossible",
            annotation: "Defensive token-only terminal",
            default: true,
          },
        ],
      },
      {
        id: "done",
        title: "Done",
        kind: "finish",
        layout: { x: 4680, y: -180 },
      },
      {
        id: "impossible",
        title: "Impossible",
        kind: "kill",
        layout: { x: 4680, y: 80 },
      },
    ];

    const nodes = layoutBlocks(blocks);
    const source = nodes.find((node) => node.block.id === "finish-route");
    const targets = new Map(nodes.map((node) => [node.block.id, node]));
    const edges = routeEdges(nodes);

    expect(source).toBeDefined();
    for (const edge of edges) {
      const target = targets.get(edge.to);
      expect(target).toBeDefined();
      expect(edge.annotationX).toBeGreaterThan(
        (source?.x ?? 0) + (source?.width ?? 0),
      );
      expect(edge.annotationX + 192).toBeLessThan(target?.x ?? 0);
    }
  });

  it("keeps nested fan-out branches in separate vertical bands", () => {
    const blocks: WorkflowBlock[] = [
      {
        id: "post-review-fanout",
        title: "Post Review Fanout",
        kind: "parallel_gateway",
        layout: { x: 4160, y: -90 },
        outgoing: [
          {
            id: "post-review-fanout-to-audit-order",
            from: "post-review-fanout",
            to: "audit-order",
            annotation: "Always audit reviewed orders",
          },
          {
            id: "post-review-fanout-to-optional-notify",
            from: "post-review-fanout",
            to: "optional-notify",
            annotation: "Evaluate optional notification branches",
          },
        ],
      },
      {
        id: "audit-order",
        title: "Audit Order",
        kind: "task",
        layout: { x: 4680, y: -180 },
        outgoing: [
          {
            id: "audit-order-to-finish-route",
            from: "audit-order",
            to: "finish-route",
            annotation: "Audit branch continues the main request",
          },
        ],
      },
      {
        id: "optional-notify",
        title: "Optional Notify",
        kind: "inclusive_gateway",
        layout: { x: 4680, y: 80 },
        outgoing: [
          {
            id: "optional-notify-to-send-notification",
            from: "optional-notify",
            to: "send-notification",
            annotation: "Notify when order has line items",
          },
          {
            id: "optional-notify-to-loyalty-note",
            from: "optional-notify",
            to: "loyalty-note",
            annotation: "Known customer loyalty note",
          },
          {
            id: "optional-notify-to-no-optional-notify",
            from: "optional-notify",
            to: "no-optional-notify",
            annotation: "No optional notification work",
            default: true,
          },
        ],
      },
      {
        id: "finish-route",
        title: "Finish Route",
        kind: "exclusive_gateway",
        layout: { x: 5200, y: -260 },
      },
      {
        id: "send-notification",
        title: "Send Notification",
        kind: "task",
        layout: { x: 5200, y: -20 },
      },
      {
        id: "loyalty-note",
        title: "Loyalty Note",
        kind: "task",
        layout: { x: 5200, y: 160 },
      },
      {
        id: "no-optional-notify",
        title: "No Optional Notify",
        kind: "kill",
        layout: { x: 5200, y: 320 },
      },
    ];

    const nodes = layoutBlocks(blocks);
    const audit = nodes.find((node) => node.block.id === "audit-order");
    const send = nodes.find((node) => node.block.id === "send-notification");
    const optional = nodes.find((node) => node.block.id === "optional-notify");
    const edges = routeEdges(nodes);
    const topOptionalBranch = edges.find(
      (edge) => edge.id === "optional-notify-to-send-notification",
    );

    expect(audit).toBeDefined();
    expect(send).toBeDefined();
    expect(optional).toBeDefined();
    expect(send?.y).toBeGreaterThan((audit?.y ?? 0) + (audit?.height ?? 0));
    expect(optional?.y).toBeGreaterThan((audit?.y ?? 0) + (audit?.height ?? 0));
    expect(topOptionalBranch?.annotationY).toBeGreaterThan(
      (audit?.y ?? 0) + (audit?.height ?? 0),
    );
    const annotations = edges.filter((edge) => edge.annotation);
    for (let index = 0; index < annotations.length; index++) {
      for (let next = index + 1; next < annotations.length; next++) {
        expect(
          annotationBoxesOverlap(annotations[index], annotations[next]),
        ).toBe(false);
      }
    }
  });

  it("auto layout keeps nested fan-out branches grouped by parent branch", () => {
    const blocks: WorkflowBlock[] = [
      {
        id: "start",
        title: "Start",
        kind: "start",
        outgoing: [
          {
            id: "start-to-post-review-fanout",
            from: "start",
            to: "post-review-fanout",
          },
        ],
      },
      {
        id: "post-review-fanout",
        title: "Post Review Fanout",
        kind: "parallel_gateway",
        outgoing: [
          {
            id: "post-review-fanout-to-audit-order",
            from: "post-review-fanout",
            to: "audit-order",
          },
          {
            id: "post-review-fanout-to-optional-notify",
            from: "post-review-fanout",
            to: "optional-notify",
          },
        ],
      },
      {
        id: "audit-order",
        title: "Audit Order",
        kind: "task",
        outgoing: [
          {
            id: "audit-order-to-finish-route",
            from: "audit-order",
            to: "finish-route",
          },
        ],
      },
      {
        id: "optional-notify",
        title: "Optional Notify",
        kind: "inclusive_gateway",
        outgoing: [
          {
            id: "optional-notify-to-send-notification",
            from: "optional-notify",
            to: "send-notification",
          },
          {
            id: "optional-notify-to-loyalty-note",
            from: "optional-notify",
            to: "loyalty-note",
          },
          {
            id: "optional-notify-to-no-optional-notify",
            from: "optional-notify",
            to: "no-optional-notify",
          },
        ],
      },
      {
        id: "finish-route",
        title: "Finish Route",
        kind: "exclusive_gateway",
      },
      {
        id: "send-notification",
        title: "Send Notification",
        kind: "task",
      },
      {
        id: "loyalty-note",
        title: "Loyalty Note",
        kind: "task",
      },
      {
        id: "no-optional-notify",
        title: "No Optional Notify",
        kind: "kill",
      },
    ];

    const positions = autoLayout(blocks);

    expect(positions.get("audit-order")?.y).toBeLessThan(
      positions.get("optional-notify")?.y ?? 0,
    );
    expect(positions.get("finish-route")?.y).toBeLessThan(
      positions.get("send-notification")?.y ?? 0,
    );
    expect(positions.get("send-notification")?.y).toBeLessThan(
      positions.get("loyalty-note")?.y ?? 0,
    );
    expect(positions.get("loyalty-note")?.y).toBeLessThan(
      positions.get("no-optional-notify")?.y ?? 0,
    );
  });
});

function annotationBoxesOverlap(
  a: { annotationX: number; annotationY: number },
  b: { annotationX: number; annotationY: number },
) {
  return (
    a.annotationX < b.annotationX + 192 &&
    a.annotationX + 192 > b.annotationX &&
    a.annotationY < b.annotationY + 72 &&
    a.annotationY + 72 > b.annotationY
  );
}
