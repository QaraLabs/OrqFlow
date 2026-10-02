import "../../../test/dom";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { Request, WorkflowBlock } from "./types";

import {
  BlockDetailsPanel,
  RequestDetailsPanel,
} from "./request-details-panel";

const request: Request = {
  requestId: "request-123456789",
  workflowId: "A",
  workflowCommitHash: "commit-123456789",
  status: "active",
  revision: 5,
  createdAt: "2026-01-01",
  updatedAt: "2026-01-01",
  context: { order_id: "order1" },
  blocks: {},
  activeExecutions: [],
};
afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

describe("request actions", () => {
  it("requires explicit cancellation confirmation and supports dismissing it", async () => {
    const user = userEvent.setup();
    const cancel = vi.fn();
    render(
      <RequestDetailsPanel
        request={request}
        isPending={false}
        onCancel={cancel}
        onRestart={vi.fn()}
        onSendMessage={vi.fn()}
      />,
    );
    await user.click(
      screen.getByRole<HTMLButtonElement>("button", {
        name: /Open cancel confirmation/,
      }),
    );
    expect(cancel).not.toHaveBeenCalled();
    await user.click(
      screen.getByRole<HTMLButtonElement>("button", {
        name: "Dismiss cancel confirmation",
      }),
    );
    expect(screen.queryByRole("dialog")).toBeNull();
    await user.click(
      screen.getByRole<HTMLButtonElement>("button", {
        name: /Open cancel confirmation/,
      }),
    );
    await user.click(
      screen.getByRole<HTMLButtonElement>("button", {
        name: /Confirm cancel request/,
      }),
    );
    expect(cancel).toHaveBeenCalledTimes(1);
  });
  it("shows an incident and offers a restart that is disabled during mutation", () => {
    const restart = vi.fn();
    const incidentRequest = {
      ...request,
      incident: {
        executionId: "e1",
        blockId: "review",
        reason: "Handler unavailable",
        createdAt: "2026-01-01",
      },
    };
    const { rerender } = render(
      <RequestDetailsPanel
        request={incidentRequest}
        isPending={false}
        onCancel={vi.fn()}
        onRestart={restart}
        onSendMessage={vi.fn()}
      />,
    );
    expect(screen.getByText("Handler unavailable")).toBeTruthy();
    fireEvent.click(
      screen.getByRole<HTMLButtonElement>("button", { name: "Restart" }),
    );
    expect(restart).toHaveBeenCalledTimes(1);
    rerender(
      <RequestDetailsPanel
        request={incidentRequest}
        isPending
        onCancel={vi.fn()}
        onRestart={restart}
        onSendMessage={vi.fn()}
      />,
    );
    expect(
      screen.getByRole<HTMLButtonElement>("button", { name: "Restart" })
        .disabled,
    ).toBe(true);
  });
  it("shows completed history, recent events and technical context without live actions", async () => {
    const user = userEvent.setup();
    render(
      <RequestDetailsPanel
        request={{
          ...request,
          status: "completed",
          events: Array.from({ length: 6 }, (_, index) => ({
            eventId: `event${index}`,
            type: "step_completed",
            message: `event ${index}`,
            occurredAt: `2026-01-0${index + 1}`,
          })),
        }}
        isPending={false}
        onCancel={vi.fn()}
        onRestart={vi.fn()}
        onSendMessage={vi.fn()}
      />,
    );
    expect(screen.queryByRole("button", { name: /Open cancel/ })).toBeNull();
    expect(screen.getByText("6 total events")).toBeTruthy();
    expect(screen.queryByText("event 0")).toBeNull();
    await user.click(screen.getByText("Technical Details"));
    expect(screen.getByText(/"order_id": "order1"/)).toBeTruthy();
  });
  it("routes message data through the supplied request-specific callback", async () => {
    const send = vi.fn().mockResolvedValue({});
    render(
      <RequestDetailsPanel
        request={{
          ...request,
          activeExecutions: [
            {
              executionId: "e1",
              blockId: "receive",
              waitingTopic: "decision",
              status: "waiting",
              updatedAt: "2026-01-01",
              startedAt: "2026-01-01",
            },
          ],
        }}
        isPending={false}
        onCancel={vi.fn()}
        onRestart={vi.fn()}
        onSendMessage={send}
      />,
    );
    fireEvent.change(
      screen.getByLabelText<HTMLTextAreaElement>("Message payload (JSON)"),
      { target: { value: '{"decision":"decline"}' } },
    );
    fireEvent.click(
      screen.getByRole<HTMLButtonElement>("button", { name: "Send message" }),
    );
    await waitFor(() =>
      expect(send).toHaveBeenCalledWith("e1", "decision", {
        decision: "decline",
      }),
    );
    expect(screen.getByText("Executions")).toBeTruthy();
  });
});

describe("block metadata and aggregate activity", () => {
  const block: WorkflowBlock = {
    id: "review",
    title: "Review",
    kind: "receive",
    sourceKind: "receiveTask",
    description: "Check the submitted order",
    topic: "decision",
    duration: "P2D",
    retry: { maxAttempts: 3, backoff: "1s" },
    color: "amber",
    position: { x: 1, y: 2, width: 100, height: 70 },
    parentId: "sub",
    childStart: "start",
    inputMappings: [{ name: "score", value: 1 }],
    outputMappings: [{ name: "result", expression: "${result}" }],
    layout: { x: 1, y: 2 },
    outgoing: [
      {
        id: "yes",
        from: "review",
        to: "approved",
        default: true,
        loopRole: "repeat",
        condition: "approved == true",
        annotation: "Success path",
      },
      { id: "exit", from: "review", to: "rejected", loopRole: "exit" },
    ],
  };
  it("shows BPMN source identity, mappings, routes and sampled token detail", () => {
    render(
      <BlockDetailsPanel
        block={block}
        tokens={[
          {
            requestId: "request1",
            executionId: "e1",
            blockId: "review",
            status: "waiting",
            tone: "active",
            updatedAt: "2026-01-01",
            wakeUpAt: "2026-01-03",
          },
          {
            requestId: "request2",
            blockId: "review",
            status: "incident",
            tone: "incident",
            updatedAt: "2026-01-01",
          },
        ]}
      />,
    );
    expect(screen.getByText("BPMN Details")).toBeTruthy();
    expect(screen.getByText("Input mappings")).toBeTruthy();
    expect(screen.getByText("Output mappings")).toBeTruthy();
    expect(screen.getByText("Default")).toBeTruthy();
    expect(screen.getByText("Repeat")).toBeTruthy();
    expect(screen.getByText("Exit")).toBeTruthy();
    expect(screen.getByText("Success path")).toBeTruthy();
    expect(screen.getByText("1 active")).toBeTruthy();
    expect(screen.getByText("1 incident")).toBeTruthy();
    expect(screen.getByText("3 attempts, 1s backoff")).toBeTruthy();
    expect(screen.getByText("Request request1")).toBeTruthy();
  });
  it("uses aggregate counts rather than synthetic request identities", () => {
    render(
      <BlockDetailsPanel
        block={{ ...block, retry: { maxAttempts: 2 } }}
        tokens={[
          {
            requestId: "aggregate",
            blockId: "review",
            status: "active",
            tone: "active",
            count: 25,
            updatedAt: "",
          },
          {
            requestId: "incidents",
            blockId: "review",
            status: "incident",
            tone: "incident",
            count: 6,
            updatedAt: "",
          },
        ]}
      />,
    );
    expect(screen.getByText("25 active")).toBeTruthy();
    expect(screen.getByText("6 incident")).toBeTruthy();
    expect(
      screen.getByText(
        "25 active or waiting · 6 incident. Use the request list to inspect individual executions.",
      ),
    ).toBeTruthy();
    expect(screen.queryByText("Request aggregat")).toBeNull();
    expect(screen.getByText("2 attempts")).toBeTruthy();
  });
  it("handles empty terminal and timer blocks", () => {
    render(
      <BlockDetailsPanel
        block={{ id: "timer", title: "Timer", kind: "timer" }}
        tokens={[]}
      />,
    );
    expect(screen.getByText("No live requests")).toBeTruthy();
    expect(screen.getAllByText("terminal")).toHaveLength(2);
    expect(screen.getByText("n/a")).toBeTruthy();
  });
});
