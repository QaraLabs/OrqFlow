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

  it("creates default gateway routes for visual connections", () => {
    const document = sampleDocument();
    const blocks = buildFlowBlocksFromDocument(document, "orders");
    const gateway = createPaletteBlock(
      document,
      "orders",
      "exclusive_gateway",
      blocks,
    );
    const kill = createPaletteBlock(document, "orders", "kill", [
      ...blocks,
      gateway,
    ]);
    const withGateway = [...blocks, gateway, kill];
    const connected = connectFlowBlocks(
      connectFlowBlocks(withGateway, gateway.id, "done"),
      gateway.id,
      kill.id,
    );

    const updated = applyBlocksToDocumentFlow(document, "orders", connected);
    const flow = updated.flows?.[0];
    const exclusive = flow?.steps?.find(
      (step) => step.name === gateway.sourceName,
    );

    expect(exclusive?.routes?.length).toBe(2);
    expect(exclusive?.routes?.[0]?.default).toBe(true);
    expect(exclusive?.routes?.[0]?.target).toBe("done");
    expect(exclusive?.routes?.[1]?.target).toBe("kill_1");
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
    const gateway = createPaletteBlock(
      document,
      "orders",
      "exclusive_gateway",
      blocks,
    );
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
