import "../../../test/dom";
import { cleanup, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { FlowToken } from "./flow-canvas";
import type { WorkflowBlock } from "./types";

import { FlowCanvas } from "./flow-canvas";

afterEach(cleanup);
describe("workflow canvas rendering", () => {
  it("shows waiting countdowns, service metadata and live aggregate badges", async () => {
    const select = vi.fn();
    const blocks: WorkflowBlock[] = [
      {
        id: "start",
        title: "Start",
        kind: "start",
        outgoing: [{ id: "s", from: "start", to: "timer" }],
      },
      {
        id: "timer",
        title: "Delay",
        kind: "timer",
        duration: "P1D",
        outgoing: [{ id: "t", from: "timer", to: "call" }],
      },
      {
        id: "call",
        title: "Charge",
        kind: "service",
        description: "Charge the customer",
        topic: "charge",
        duration: "P2D",
        retry: { maxAttempts: 3, backoff: "2s" },
        color: "blue",
        outgoing: [
          {
            id: "c",
            from: "call",
            to: "finish",
            condition: "approved",
            annotation: "Approved only",
            label: "Success",
            default: true,
          },
        ],
      },
      { id: "finish", title: "Done", kind: "finish" },
    ];
    const tokens: FlowToken[] = [
      {
        requestId: "r",
        executionId: "e",
        blockId: "timer",
        status: "waiting",
        tone: "active",
        count: 4,
        updatedAt: "2026-01-01",
        wakeUpAt: "2026-01-01T01:01:01Z",
      },
      {
        requestId: "r2",
        blockId: "call",
        status: "incident",
        tone: "incident",
        count: 2,
        updatedAt: "2026-01-01",
      },
    ];
    render(
      <FlowCanvas
        blocks={blocks}
        tokens={tokens}
        now="2026-01-01T00:00:00Z"
        onSelectBlock={select}
      />,
    );
    expect(await screen.findByText("Charge the customer")).toBeTruthy();
    expect(screen.getByText("charge")).toBeTruthy();
    expect(screen.getByText("4")).toBeTruthy();
    fireEvent.mouseEnter(screen.getByText("Success"));
    expect(screen.getByText("Default route")).toBeTruthy();
    fireEvent.mouseLeave(screen.getByText("Success"));
    fireEvent.click(screen.getByLabelText(/Charge.*block with 1 tokens/));
    expect(select).toHaveBeenCalledWith("call");
    fireEvent.click(screen.getByRole("button", { name: "Flow Start" }));
  });
  it("retains imported subprocess shape and source node labels", async () => {
    const blocks: WorkflowBlock[] = [
      {
        id: "sub",
        title: "Embedded",
        kind: "subprocess",
        position: { x: 0, y: 0, width: 450, height: 250 },
        sourceKind: "subProcess",
      },
      {
        id: "node",
        title: "Check",
        kind: "exclusiveGateway",
        parentId: "sub",
        position: { x: 100, y: 70, width: 60, height: 60 },
        sourceKind: "exclusiveGateway",
      },
    ];
    render(<FlowCanvas blocks={blocks} />);
    expect(await screen.findByText("Embedded · subprocess")).toBeTruthy();
    expect(screen.getByText("Check")).toBeTruthy();
  });
  it("explains an empty runtime graph", () => {
    render(<FlowCanvas blocks={[]} framed={false} />);
    expect(screen.getByText("No workflow deployed")).toBeTruthy();
  });
});

describe("canvas route semantics", () => {
  it.each(["again", "repeat", "exit", "wait", "time", "join"] as const)(
    "reveals %s route semantics on hover",
    async (loopRole) => {
      render(
        <FlowCanvas
          blocks={[
            {
              id: "start",
              title: "Begin",
              kind: "start",
              outgoing: [
                {
                  id: "edge",
                  from: "start",
                  to: "end",
                  loopRole,
                  label: "Route label",
                  condition: "score > 0",
                  annotation: "Route explanation",
                },
              ],
            },
            { id: "end", title: "End", kind: "end" },
          ]}
        />,
      );
      const label = await screen.findByText("Route label");
      fireEvent.mouseEnter(label);
      expect(
        screen.getByText(
          `${loopRole[0].toUpperCase()}${loopRole.slice(1)} route`,
        ),
      ).toBeTruthy();
      expect(screen.getByText("score > 0")).toBeTruthy();
      fireEvent.mouseLeave(label);
      fireEvent.mouseEnter(screen.getByText("Route explanation"));
      expect(screen.getByText("score > 0")).toBeTruthy();
      fireEvent.mouseLeave(screen.getByText("Route explanation"));
    },
  );
  it.each([
    ["2026-01-01T00:00:00Z", "due"],
    ["2026-01-01T00:00:20Z", "20s left"],
    ["not-a-date", "not-a-date"],
  ])("shows timer countdown %s", async (wakeUpAt, expected) => {
    render(
      <FlowCanvas
        blocks={[
          { id: "timer", title: "Wait", kind: "timer", duration: "P1D" },
        ]}
        now="2026-01-01T00:00:00Z"
        tokens={[
          {
            requestId: "r",
            blockId: "timer",
            status: "waiting",
            tone: "active",
            wakeUpAt,
            updatedAt: "",
          },
        ]}
      />,
    );
    expect(await screen.findByText(expected)).toBeTruthy();
  });
  it("shows mixed incidents and activity and all supported colored shapes", async () => {
    const colors = ["black", "green", "amber", "purple", "white"] as const;
    const blocks: WorkflowBlock[] = colors.map((color) => ({
      id: color,
      title: color,
      kind: "task",
      color,
      topic: "work",
      retry: { maxAttempts: 2 },
    }));
    blocks.push(
      { id: "gateway", title: "Split", kind: "fork" },
      { id: "kill", title: "Terminate", kind: "kill" },
      { id: "timer", title: "No wait", kind: "timer", duration: "PT1H" },
    );
    render(
      <FlowCanvas
        blocks={blocks}
        tokens={[
          {
            requestId: "r1",
            blockId: "black",
            tone: "active",
            status: "active",
            updatedAt: "",
          },
          {
            requestId: "r2",
            blockId: "black",
            tone: "incident",
            status: "incident",
            updatedAt: "",
          },
        ]}
      />,
    );
    expect(
      await screen.findByLabelText("1 active and 1 incident tokens"),
    ).toBeTruthy();
    for (const color of colors) expect(screen.getByText(color)).toBeTruthy();
    expect(screen.getByText("PT1H")).toBeTruthy();
  });
});
