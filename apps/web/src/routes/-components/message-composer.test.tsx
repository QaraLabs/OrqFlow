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

import type { Execution } from "./types";

import { MessageComposer, parseMessagePayload } from "./message-composer";

const waiting: Execution = {
  executionId: "receive-one",
  blockId: "approval",
  status: "waiting",
  waitingTopic: "decision",
  startedAt: "2026-01-01",
  updatedAt: "2026-01-01",
};
afterEach(cleanup);

describe("message composer", () => {
  it.each(["null", "[]", "true", "2", '"text"'])(
    "rejects non-object payload %s",
    (source) => {
      expect(() => parseMessagePayload(source)).toThrow(
        "Message payload must be a JSON object.",
      );
    },
  );
  it("rejects malformed JSON and accepts arbitrary object fields", () => {
    expect(() => parseMessagePayload("{")).toThrow(
      "Enter valid JSON for the message.",
    );
    expect(
      parseMessagePayload('{"declined":true,"nested":{"score":0}}'),
    ).toEqual({ declined: true, nested: { score: 0 } });
  });
  it("renders nothing without a waiting receive execution", () => {
    const { container } = render(
      <MessageComposer
        executions={[{ ...waiting, status: "active" }]}
        isPending={false}
        onSend={vi.fn()}
      />,
    );
    expect(container.textContent).toBe("");
  });
  it("does not offer receive-message delivery for manual tasks or boundary watchers", () => {
    const { container } = render(
      <MessageComposer
        executions={[
          {
            ...waiting,
            waitingTopic: "task:review",
            taskId: "task1",
            taskTopic: "review",
          },
          { ...waiting, executionId: "watcher", scopeInterruptId: "boundary" },
        ]}
        isPending={false}
        onSend={vi.fn()}
      />,
    );
    expect(container.textContent).toBe("");
  });
  it("validates input, submits custom data, and clears data after delivery", async () => {
    const send = vi.fn().mockResolvedValue({});
    render(
      <MessageComposer
        executions={[waiting]}
        isPending={false}
        onSend={send}
      />,
    );
    fireEvent.change(
      screen.getByLabelText<HTMLTextAreaElement>("Message payload (JSON)"),
      { target: { value: "[]" } },
    );
    fireEvent.click(
      screen.getByRole<HTMLButtonElement>("button", { name: "Send message" }),
    );
    expect(
      await screen.findByText("Message payload must be a JSON object."),
    ).toBeTruthy();
    expect(send).not.toHaveBeenCalled();
    expect(
      screen
        .getByLabelText<HTMLTextAreaElement>("Message payload (JSON)")
        .getAttribute("aria-invalid"),
    ).toBe("true");
    fireEvent.change(
      screen.getByLabelText<HTMLTextAreaElement>("Message payload (JSON)"),
      { target: { value: '{"approved":false}' } },
    );
    fireEvent.click(
      screen.getByRole<HTMLButtonElement>("button", { name: "Send message" }),
    );
    await waitFor(() =>
      expect(send).toHaveBeenCalledWith("receive-one", "decision", {
        approved: false,
      }),
    );
    await waitFor(() =>
      expect(
        screen.getByLabelText<HTMLTextAreaElement>("Message payload (JSON)")
          .value,
      ).toBe("{}"),
    );
  });
  it("keeps failed input available for correction and disables pending delivery", async () => {
    const send = vi
      .fn()
      .mockRejectedValue(new Error("wait was already consumed"));
    const { rerender } = render(
      <MessageComposer
        executions={[waiting]}
        isPending={false}
        onSend={send}
      />,
    );
    fireEvent.change(
      screen.getByLabelText<HTMLTextAreaElement>("Message payload (JSON)"),
      { target: { value: '{"answer":42}' } },
    );
    fireEvent.click(
      screen.getByRole<HTMLButtonElement>("button", { name: "Send message" }),
    );
    expect(await screen.findByText("wait was already consumed")).toBeTruthy();
    expect(
      screen.getByLabelText<HTMLTextAreaElement>("Message payload (JSON)")
        .value,
    ).toBe('{"answer":42}');
    rerender(
      <MessageComposer executions={[waiting]} isPending onSend={send} />,
    );
    expect(
      screen.getByRole<HTMLButtonElement>("button", { name: "Send message" })
        .disabled,
    ).toBe(true);
  });
  it("can target a second concurrent wait", async () => {
    Element.prototype.scrollIntoView = vi.fn();
    const user = userEvent.setup();
    const send = vi.fn().mockResolvedValue({});
    render(
      <MessageComposer
        executions={[
          waiting,
          {
            ...waiting,
            executionId: "receive-two",
            blockId: "shipping",
            waitingTopic: "shipment",
          },
        ]}
        isPending={false}
        onSend={send}
      />,
    );
    await user.click(screen.getByRole("combobox"));
    await user.click(await screen.findByRole("option", { name: /shipping/ }));
    await user.click(
      screen.getByRole<HTMLButtonElement>("button", { name: "Send message" }),
    );
    await waitFor(() =>
      expect(send).toHaveBeenCalledWith("receive-two", "shipment", {}),
    );
  });
  it("reports non-Error delivery failures", async () => {
    render(
      <MessageComposer
        executions={[waiting]}
        isPending={false}
        onSend={vi.fn().mockRejectedValue("offline")}
      />,
    );
    fireEvent.click(
      screen.getByRole<HTMLButtonElement>("button", { name: "Send message" }),
    );
    expect(
      await screen.findByText("Could not deliver the message."),
    ).toBeTruthy();
  });
});
