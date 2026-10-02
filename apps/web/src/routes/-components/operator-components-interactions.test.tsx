import {
  act,
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { CopyableText } from "./operator-components";

afterEach(() => {
  cleanup();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});
describe("copyable operator identifiers", () => {
  it("expands a shortened value and copies the complete identifier", async () => {
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, "clipboard", {
      configurable: true,
      value: { writeText },
    });
    render(
      <CopyableText
        value="request-complete-identifier"
        shortValue="request"
        expandable
      />,
    );
    expect(screen.getByText("request")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Expand value" }));
    expect(screen.getByText("request-complete-identifier")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Collapse value" }));
    fireEvent.click(screen.getByRole("button", { name: "Copy value" }));
    await waitFor(() =>
      expect(writeText).toHaveBeenCalledWith("request-complete-identifier"),
    );
    expect(await screen.findByTitle("Copied")).toBeTruthy();
  });
  it("clears transient copied feedback and ignores empty values", async () => {
    vi.useFakeTimers();
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, "clipboard", {
      configurable: true,
      value: { writeText },
    });
    const { rerender } = render(
      <CopyableText value="full" displayValue="Display name" />,
    );
    await act(async () => {
      fireEvent.click(screen.getByRole("button", { name: "Display name" }));
    });
    expect(screen.getByTitle("Copied")).toBeTruthy();
    act(() => vi.advanceTimersByTime(1200));
    expect(screen.getByTitle("Copy value")).toBeTruthy();
    rerender(<CopyableText value="" />);
    fireEvent.click(screen.getByRole("button", { name: "Copy value" }));
    expect(writeText).toHaveBeenCalledTimes(1);
  });
});
