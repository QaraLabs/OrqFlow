import { describe, expect, it } from "vitest";

import type { WorkflowBlock } from "./types";

import {
  autoLayout,
  layoutBlocks,
  nodeSize,
  routeEdges,
  withScopeInterruptEdges,
} from "./flow-layout";

describe("flow layout", () => {
  it("keeps BPMN boundary handlers attached to their declared activity", () => {
    const blocks: WorkflowBlock[] = [
      {
        id: "process",
        title: "Process",
        kind: "subprocess",
        sourceKind: "subProcess",
        childStart: "start",
        outgoing: [{ id: "process-done", from: "process", to: "done" }],
      },
      {
        id: "activity",
        title: "Review",
        kind: "service",
        sourceKind: "serviceTask",
        outgoing: [{ id: "activity-done", from: "activity", to: "done" }],
      },
      {
        id: "descendant",
        title: "Nested task",
        kind: "task",
        sourceKind: "task",
      },
      {
        id: "boundary",
        title: "Review timeout",
        kind: "task",
        sourceKind: "boundaryEvent",
        outgoing: [{ id: "boundary-handler", from: "boundary", to: "handler" }],
      },
      {
        id: "handler",
        title: "Timeout path",
        kind: "end",
        sourceKind: "endEvent",
      },
      { id: "done", title: "Done", kind: "end", sourceKind: "endEvent" },
    ];
    const scopes = [
      {
        id: "review-scope",
        activityId: "activity",
        blocks: ["process", "activity", "descendant", "boundary"],
        interrupts: [{ id: "boundary", target: "handler", duration: "PT5M" }],
      },
    ];

    const result = withScopeInterruptEdges(blocks, scopes);

    expect(result.find((block) => block.id === "activity")?.outgoing).toEqual(
      blocks[1].outgoing,
    );
    expect(result.find((block) => block.id === "descendant")?.outgoing).toBe(
      undefined,
    );
    expect(result.find((block) => block.id === "boundary")?.outgoing).toEqual(
      blocks[3].outgoing,
    );
    expect(result).toEqual(blocks);
  });

  it("preserves synthetic scope interrupt edges for DSL scopes", () => {
    const blocks: WorkflowBlock[] = [
      { id: "first", title: "First", kind: "service" },
      { id: "second", title: "Second", kind: "task" },
      { id: "target", title: "Target", kind: "end" },
    ];

    const result = withScopeInterruptEdges(blocks, [
      {
        id: "dsl-scope",
        blocks: ["first", "second"],
        interrupts: [{ id: "timeout", target: "target", duration: "5m" }],
      },
    ]);

    expect(result.find((block) => block.id === "first")?.outgoing).toEqual([
      {
        id: "scope:dsl-scope:first:timeout",
        from: "first",
        to: "target",
        label: "after 5m",
      },
    ]);
    expect(
      result.find((block) => block.id === "second")?.outgoing,
    ).toHaveLength(1);
  });

  it("preserves BPMN DI positions for XML source kinds without collision relayout", () => {
    const blocks: WorkflowBlock[] = [
      {
        id: "diagram-task-a",
        title: "First task",
        kind: "task",
        sourceKind: "serviceTask",
        position: { x: 120, y: 80, width: 104, height: 82 },
      },
      {
        id: "diagram-task-b",
        title: "Second task",
        kind: "task",
        sourceKind: "exclusiveGateway",
        position: { x: 160, y: 90, width: 96, height: 72 },
      },
    ];

    expect(layoutBlocks(blocks)).toEqual([
      { block: blocks[0], x: 120, y: 80, width: 104, height: 82 },
      { block: blocks[1], x: 160, y: 90, width: 96, height: 72 },
    ]);
  });

  it("uses source dimensions when sizing BPMN nodes", () => {
    expect(
      nodeSize({
        id: "start",
        title: "Start",
        kind: "start",
        sourceKind: "startEvent",
        position: { x: 40, y: 260, width: 60, height: 60 },
      }),
    ).toEqual({ width: 60, height: 60 });
  });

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

  it("keeps disconnected terminal outcomes in the last workflow column", () => {
    const positions = autoLayout([
      {
        id: "start",
        title: "Start",
        kind: "start",
        outgoing: [{ id: "start-review", from: "start", to: "review" }],
      },
      {
        id: "review",
        title: "Review",
        kind: "receive",
        outgoing: [{ id: "review-approved", from: "review", to: "approved" }],
      },
      { id: "approved", title: "Approved", kind: "finish" },
      { id: "rejected", title: "Rejected", kind: "finish" },
      { id: "expired", title: "Expired", kind: "finish" },
    ]);

    expect(positions.get("rejected")?.x).toBe(positions.get("approved")?.x);
    expect(positions.get("expired")?.x).toBe(positions.get("approved")?.x);
    expect(
      (positions.get("approved")?.x ?? 0) - (positions.get("start")?.x ?? 0),
    ).toBeLessThan(1000);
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
        duration: "30s",
        retry: { maxAttempts: 3, backoff: "1s" },
      }).height,
    ).toBeGreaterThan(nodeSize("service").height);
  });

  it("gives compact nodes enough room for their labels", () => {
    expect(nodeSize("start")).toEqual({ width: 128, height: 72 });
    expect(nodeSize("finish")).toEqual({ width: 128, height: 72 });
    expect(nodeSize("choose")).toEqual({ width: 88, height: 88 });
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
    const routeNode = layoutBlocks(blocks).find(
      (node) => node.block.id === "route",
    );
    expect(edges[0]?.annotationY).toBeLessThan(routeNode?.y ?? 0);
    expect(edges[1]?.annotationY).toBeGreaterThan(
      (routeNode?.y ?? 0) + (routeNode?.height ?? 0),
    );
    expect(edges[2]?.annotationY).toBeGreaterThan(
      (routeNode?.y ?? 0) + (routeNode?.height ?? 0),
    );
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

  it("moves gateway route labels out of sibling nodes", () => {
    const blocks: WorkflowBlock[] = [
      {
        id: "optional-notify",
        title: "Optional Notify",
        kind: "choose",
        layout: { x: 4906, y: 506 },
        outgoing: [
          {
            id: "optional-notify-to-send-notification",
            from: "optional-notify",
            to: "send-notification",
            condition: "items != null",
          },
          {
            id: "optional-notify-to-loyalty-note",
            from: "optional-notify",
            to: "loyalty-note",
            condition: 'customer_id == "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa"',
          },
          {
            id: "optional-notify-to-review-join",
            from: "optional-notify",
            to: "review-join",
            default: true,
          },
        ],
      },
      {
        id: "send-notification",
        title: "Send Notification",
        kind: "task",
        layout: { x: 5412, y: 242 },
      },
      {
        id: "loyalty-note",
        title: "Loyalty Note",
        kind: "task",
        layout: { x: 5412, y: 616 },
      },
      {
        id: "review-join",
        title: "Review Join",
        kind: "join",
        layout: { x: 5962, y: 264 },
      },
    ];

    const nodes = layoutBlocks(blocks);
    const edges = routeEdges(nodes);

    for (const edge of edges) {
      for (const node of nodes) {
        expect(labelOverlapsNode(edge, node)).toBe(false);
      }
    }
    const annotated = edges.filter((edge) => edge.annotation);
    for (const edge of edges) {
      for (const annotatedEdge of annotated) {
        expect(labelOverlapsAnnotation(edge, annotatedEdge)).toBe(false);
      }
    }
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

  it("auto layout places v1 joins after every incoming branch", () => {
    const blocks: WorkflowBlock[] = [
      {
        id: "start",
        title: "Start",
        kind: "start",
        outgoing: [{ id: "start-to-price", from: "start", to: "price" }],
      },
      {
        id: "price",
        title: "Price",
        kind: "service",
        outgoing: [{ id: "price-to-repeat", from: "price", to: "reprice" }],
      },
      {
        id: "reprice",
        title: "Reprice",
        kind: "repeat",
        outgoing: [
          {
            id: "reprice-again",
            from: "reprice",
            to: "price",
            loopRole: "again",
          },
          { id: "reprice-exit", from: "reprice", to: "route" },
          { id: "reprice-timeout", from: "reprice", to: "pricing-timeout" },
        ],
      },
      {
        id: "route",
        title: "Route",
        kind: "choose",
        outgoing: [
          { id: "route-to-auto", from: "route", to: "auto-approve" },
          { id: "route-to-skip", from: "route", to: "skip-notify" },
        ],
      },
      {
        id: "auto-approve",
        title: "Auto Approve",
        kind: "task",
        outgoing: [
          { id: "auto-to-review", from: "auto-approve", to: "review-note" },
        ],
      },
      {
        id: "review-note",
        title: "Review Note",
        kind: "task",
        outgoing: [{ id: "review-to-fork", from: "review-note", to: "fanout" }],
      },
      {
        id: "fanout",
        title: "Fanout",
        kind: "fork",
        outgoing: [
          { id: "fanout-to-audit", from: "fanout", to: "audit-order" },
          { id: "fanout-to-notify", from: "fanout", to: "optional-notify" },
        ],
      },
      {
        id: "audit-order",
        title: "Audit Order",
        kind: "task",
        outgoing: [
          { id: "audit-to-join", from: "audit-order", to: "review-join" },
        ],
      },
      {
        id: "optional-notify",
        title: "Optional Notify",
        kind: "choose",
        outgoing: [
          {
            id: "notify-to-send",
            from: "optional-notify",
            to: "send-notification",
          },
          {
            id: "notify-to-loyalty",
            from: "optional-notify",
            to: "loyalty-note",
          },
          {
            id: "notify-to-join",
            from: "optional-notify",
            to: "review-join",
          },
        ],
      },
      {
        id: "send-notification",
        title: "Send Notification",
        kind: "task",
        outgoing: [
          {
            id: "send-to-join",
            from: "send-notification",
            to: "review-join",
          },
        ],
      },
      {
        id: "loyalty-note",
        title: "Loyalty Note",
        kind: "task",
        outgoing: [
          { id: "loyalty-to-join", from: "loyalty-note", to: "review-join" },
        ],
      },
      {
        id: "review-join",
        title: "Review Join",
        kind: "join",
        outgoing: [{ id: "join-to-done", from: "review-join", to: "done" }],
      },
      { id: "skip-notify", title: "Skip Notify", kind: "end" },
      { id: "pricing-timeout", title: "Pricing Timeout", kind: "end" },
      { id: "done", title: "Done", kind: "end" },
    ];

    const positions = autoLayout(blocks);

    expect(positions.get("review-join")?.x).toBeGreaterThan(
      positions.get("send-notification")?.x ?? 0,
    );
    expect(positions.get("review-join")?.x).toBeGreaterThan(
      positions.get("loyalty-note")?.x ?? 0,
    );
    expect(positions.get("done")?.x).toBeGreaterThan(
      positions.get("review-join")?.x ?? 0,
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

function labelOverlapsNode(
  edge: {
    label?: string;
    condition?: string;
    default?: boolean;
    labelX: number;
    labelY: number;
  },
  node: { x: number; y: number; width: number; height: number },
) {
  const text = edge.label ?? edge.condition ?? (edge.default ? "default" : "");
  const width = Math.min(320, Math.max(48, text.length * 7 + 16));
  const box = {
    x: edge.labelX - width / 2,
    y: edge.labelY - 11,
    width,
    height: 22,
  };
  return (
    box.x < node.x + node.width &&
    box.x + box.width > node.x &&
    box.y < node.y + node.height &&
    box.y + box.height > node.y
  );
}

function labelOverlapsAnnotation(
  edge: {
    label?: string;
    condition?: string;
    default?: boolean;
    labelX: number;
    labelY: number;
  },
  annotatedEdge: {
    annotation?: string;
    annotationX: number;
    annotationY: number;
  },
) {
  if (!annotatedEdge.annotation) {
    return false;
  }
  const text = edge.label ?? edge.condition ?? (edge.default ? "default" : "");
  const width = Math.min(320, Math.max(48, text.length * 7 + 16));
  const box = {
    x: edge.labelX - width / 2,
    y: edge.labelY - 11,
    width,
    height: 22,
  };
  const annotation = {
    x: annotatedEdge.annotationX,
    y: annotatedEdge.annotationY,
    width: 192,
    height: 72,
  };
  return (
    box.x < annotation.x + annotation.width &&
    box.x + box.width > annotation.x &&
    box.y < annotation.y + annotation.height &&
    box.y + box.height > annotation.y
  );
}
