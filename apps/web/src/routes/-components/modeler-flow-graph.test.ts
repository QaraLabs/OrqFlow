import { describe, expect, it } from "vitest";

import type { OrqDocument } from "./types";

import {
  applyBlocksToDocumentFlow,
  buildFlowBlocksFromDocument,
  connectFlowBlocks,
  createPaletteBlock,
  updateFlowEdgeDetails,
} from "./modeler-flow-graph";

function sampleDocument(): OrqDocument {
  return {
    syntax: "orq/v1",
    package: "demo.orders.v1",
    receivers: [{ name: "CreateOrderReceiver", accepts: "CreateOrder" }],
    cubes: [
      { name: "ValidateOrder", input: "CreateOrder", output: "Decision" },
    ],
    flows: [
      {
        name: "orders",
        receiver: "CreateOrderReceiver",
        steps: [
          {
            name: "validate_order",
            kind: "service",
            cube: "ValidateOrder",
            next: "done",
            note: "Validate request",
          },
          {
            name: "done",
            kind: "finish",
            color: "green",
          },
        ],
        returns: "Decision",
      },
    ],
    layouts: [
      {
        flow: "orders",
        blocks: [
          { blockId: "start", x: 132, y: 132 },
          { blockId: "validate-order", x: 660, y: 132 },
          { blockId: "done", x: 1188, y: 132 },
        ],
      },
    ],
  };
}

describe("modeler flow graph helpers", () => {
  it("builds workflow blocks from flow steps and layout", () => {
    const blocks = buildFlowBlocksFromDocument(sampleDocument(), "orders");

    expect(blocks.map((block) => block.id)).toEqual([
      "start",
      "validate-order",
      "done",
    ]);
    expect(blocks[0]?.outgoing?.[0]?.to).toBe("validate-order");
    expect(blocks[1]?.outgoing?.[0]?.annotation).toBe("Validate request");
    expect(blocks[1]?.cube).toBe("ValidateOrder");
    expect(blocks[2]?.layout).toEqual({ x: 1188, y: 132 });
  });

  it("maps join arrival markers to visual incoming edges", () => {
    const document: OrqDocument = {
      syntax: "orq/v1",
      package: "demo.orders.v1",
      receivers: [{ name: "CreateOrderReceiver", accepts: "CreateOrder" }],
      flows: [
        {
          name: "orders",
          receiver: "CreateOrderReceiver",
          steps: [
            {
              name: "review",
              kind: "fork",
              routes: [{ target: "audit" }, { target: "notify" }],
            },
            { name: "audit", kind: "task", next: "audit_done" },
            { name: "notify", kind: "task", next: "notify_done" },
            {
              name: "review_join",
              kind: "join",
              joinMode: "all",
              next: "done",
              routes: [
                { target: "audit_done", role: "join" },
                { target: "notify_done", role: "join", optional: true },
              ],
            },
            { name: "done", kind: "end", status: "ok" },
          ],
        },
      ],
    };

    const blocks = buildFlowBlocksFromDocument(document, "orders");
    const audit = blocks.find((block) => block.id === "audit");
    const notify = blocks.find((block) => block.id === "notify");
    const join = blocks.find((block) => block.id === "review-join");

    expect(audit?.outgoing?.[0]).toMatchObject({
      to: "review-join",
      label: "audit_done",
    });
    expect(notify?.outgoing?.[0]).toMatchObject({
      to: "review-join",
      label: "notify_done optional",
    });
    expect(join?.outgoing?.[0]?.to).toBe("done");
  });

  it("preserves join arrivals when saving visual flow blocks", () => {
    const document: OrqDocument = {
      syntax: "orq/v1",
      package: "demo.orders.v1",
      receivers: [{ name: "CreateOrderReceiver", accepts: "CreateOrder" }],
      flows: [
        {
          name: "orders",
          receiver: "CreateOrderReceiver",
          steps: [
            { name: "audit", kind: "task", next: "audit_done" },
            { name: "notify", kind: "task", next: "notify_done" },
            {
              name: "review_join",
              kind: "join",
              joinMode: "all",
              next: "done",
              routes: [
                { target: "audit_done", role: "join" },
                { target: "notify_done", role: "join", optional: true },
              ],
            },
            { name: "done", kind: "end", status: "ok" },
          ],
        },
      ],
    };

    const blocks = buildFlowBlocksFromDocument(document, "orders");
    const updated = applyBlocksToDocumentFlow(document, "orders", blocks);
    const join = updated.flows?.[0]?.steps?.find(
      (step) => step.name === "review_join",
    );

    expect(join).toMatchObject({
      kind: "join",
      joinMode: "all",
      next: "done",
    });
    expect(join?.routes).toEqual([
      { target: "audit_done", role: "join" },
      { target: "notify_done", role: "join", optional: true },
    ]);
  });

  it("preserves repeat timeout target when saving visual flow blocks", () => {
    const document: OrqDocument = {
      syntax: "orq/v1",
      package: "demo.orders.v1",
      receivers: [{ name: "CreateOrderReceiver", accepts: "CreateOrder" }],
      flows: [
        {
          name: "orders",
          receiver: "CreateOrderReceiver",
          steps: [
            {
              name: "price",
              kind: "service",
              cube: "PriceOrder",
              next: "reprice",
            },
            {
              name: "reprice",
              kind: "repeat",
              timeout: "2m",
              next: "pricing_timeout",
              routes: [
                {
                  target: "price",
                  role: "again",
                  delay: "1s",
                  condition: 'status == "retry"',
                  annotation: "try again",
                },
                { target: "done", role: "exit", default: true },
              ],
            },
            { name: "pricing_timeout", kind: "end", status: "failure" },
            { name: "done", kind: "end", status: "ok" },
          ],
        },
      ],
    };

    const blocks = buildFlowBlocksFromDocument(document, "orders");
    const updated = applyBlocksToDocumentFlow(document, "orders", blocks);
    const repeat = updated.flows?.[0]?.steps?.find(
      (step) => step.name === "reprice",
    );

    expect(repeat).toMatchObject({
      kind: "repeat",
      timeout: "2m",
      next: "pricing_timeout",
    });
    expect(repeat?.routes?.map((route) => route.role)).toEqual([
      "again",
      "exit",
    ]);
    expect(repeat?.routes?.[0]?.delay).toBe("1s");
    expect(repeat?.routes?.some((route) => route.role === "time")).toBe(false);
  });

  it("creates and connects a new palette block back into the document flow", () => {
    const document = sampleDocument();
    const blocks = buildFlowBlocksFromDocument(document, "orders");
    const review = createPaletteBlock(document, "orders", "task", blocks);
    const withReview = [...blocks, review];
    const withStartConnected = connectFlowBlocks(
      withReview,
      "start",
      review.id,
    );
    const withReviewConnected = connectFlowBlocks(
      withStartConnected,
      review.id,
      "done",
    );

    const updated = applyBlocksToDocumentFlow(
      document,
      "orders",
      withReviewConnected,
    );
    const flow = updated.flows?.[0];

    expect(flow?.steps?.[0]?.name).toBe("task_1");
    expect(flow?.steps?.[0]?.next).toBe("done");
    expect(
      updated.layouts?.[0]?.blocks?.some(
        (block) => block.blockId === review.id,
      ),
    ).toBe(true);
  });

  it("uses the dropped canvas position when creating a palette block", () => {
    const document = sampleDocument();
    const blocks = buildFlowBlocksFromDocument(document, "orders");
    const dropped = createPaletteBlock(document, "orders", "task", blocks, {
      x: 424,
      y: 256,
    });

    expect(dropped.layout).toEqual({ x: 424, y: 256 });
  });

  it("does not create incoming connections to start", () => {
    const document = sampleDocument();
    const blocks = buildFlowBlocksFromDocument(document, "orders");
    const review = createPaletteBlock(document, "orders", "task", blocks);
    const connected = connectFlowBlocks(
      [...blocks, review],
      review.id,
      "start",
    );

    expect(connected.find((block) => block.id === review.id)?.outgoing).toEqual(
      [],
    );
  });

  it("creates default choose routes for visual connections", () => {
    const document = sampleDocument();
    const blocks = buildFlowBlocksFromDocument(document, "orders");
    const gateway = createPaletteBlock(document, "orders", "choose", blocks);
    const end = createPaletteBlock(document, "orders", "end", [
      ...blocks,
      gateway,
    ]);
    const withGateway = [...blocks, gateway, end];
    const connected = connectFlowBlocks(
      connectFlowBlocks(withGateway, gateway.id, "done"),
      gateway.id,
      end.id,
    );

    const updated = applyBlocksToDocumentFlow(document, "orders", connected);
    const flow = updated.flows?.[0];
    const choose = flow?.steps?.find(
      (step) => step.name === gateway.sourceName,
    );

    expect(choose?.routes?.length).toBe(2);
    expect(choose?.routes?.[0]?.default).toBe(true);
    expect(choose?.routes?.[0]?.target).toBe("done");
    expect(choose?.routes?.[1]?.target).toBe("end_1");
  });

  it("preserves non-default gateway conditions when adding an unrelated block", () => {
    const document: OrqDocument = {
      syntax: "orq/v1",
      package: "demo.orders.v1",
      receivers: [{ name: "CreateOrderReceiver", accepts: "CreateOrder" }],
      flows: [
        {
          name: "orders",
          receiver: "CreateOrderReceiver",
          steps: [
            {
              name: "route_order",
              kind: "exclusive_gateway",
              routes: [
                {
                  target: "review",
                  condition: 'customer_id != ""',
                },
                {
                  target: "reject",
                  default: true,
                },
              ],
            },
            { name: "review", kind: "task", next: "done" },
            { name: "reject", kind: "kill" },
            { name: "done", kind: "finish" },
          ],
        },
      ],
      layouts: [
        {
          flow: "orders",
          blocks: [
            { blockId: "start", x: 0, y: 0 },
            { blockId: "route-order", x: 200, y: 0 },
            { blockId: "review", x: 400, y: 0 },
            { blockId: "reject", x: 400, y: 160 },
            { blockId: "done", x: 600, y: 0 },
          ],
        },
      ],
    };

    const blocks = buildFlowBlocksFromDocument(document, "orders");
    const added = createPaletteBlock(document, "orders", "task", blocks);
    const updated = applyBlocksToDocumentFlow(document, "orders", [
      ...blocks,
      added,
    ]);

    const routeOrder = updated.flows?.[0]?.steps?.find(
      (step) => step.name === "route_order",
    );

    expect(routeOrder?.routes?.[0]).toEqual({
      target: "review",
      condition: 'customer_id != ""',
      annotation: undefined,
    });
    expect(routeOrder?.routes?.[1]?.default).toBe(true);
    expect(routeOrder?.routes?.filter((route) => route.default).length).toBe(1);
  });

  it("persists edited gateway route metadata from the visual edge state", () => {
    const document = sampleDocument();
    const blocks = buildFlowBlocksFromDocument(document, "orders");
    const gateway = createPaletteBlock(document, "orders", "choose", blocks);
    const review = createPaletteBlock(document, "orders", "task", [
      ...blocks,
      gateway,
    ]);
    const withGateway = [...blocks, gateway, review];
    const connected = connectFlowBlocks(
      connectFlowBlocks(withGateway, gateway.id, "done"),
      gateway.id,
      review.id,
    );
    const reviewEdgeId = connected
      .find((block) => block.id === gateway.id)
      ?.outgoing?.find((edge) => edge.to === review.id)?.id;

    expect(reviewEdgeId).toBeTruthy();

    const edited = updateFlowEdgeDetails(connected, reviewEdgeId!, {
      condition: 'customer_id != ""',
    });
    const updated = applyBlocksToDocumentFlow(document, "orders", edited);
    const exclusive = updated.flows?.[0]?.steps?.find(
      (step) => step.name === gateway.sourceName,
    );

    expect(
      exclusive?.routes?.find((route) => route.target === review.sourceName),
    ).toMatchObject({
      target: review.sourceName,
      condition: 'customer_id != ""',
    });
  });
});
