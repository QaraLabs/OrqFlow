import {
  act,
  cleanup,
  render,
  renderHook,
  screen,
} from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { SyncErrorToast } from "./sync-error-toast";
import { useRequestSelection } from "./use-request-selection";

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});
describe("operator feedback and selection", () => {
  it("fades then dismisses sync failures and replaces pending timers on new errors", () => {
    vi.useFakeTimers();
    const { rerender } = render(<SyncErrorToast notice={null} />);
    expect(screen.queryByRole("alert")).toBeNull();
    rerender(
      <SyncErrorToast
        notice={{ id: "1", title: "Sync timeout", message: "History failed" }}
      />,
    );
    expect(screen.getByRole("alert").textContent).toContain("History failed");
    act(() => vi.advanceTimersByTime(4200));
    expect(screen.getByRole("alert").className).toContain("opacity-0");
    rerender(
      <SyncErrorToast
        notice={{ id: "2", title: "Sync timeout", message: "Activity failed" }}
      />,
    );
    act(() => vi.advanceTimersByTime(450));
    expect(screen.getByRole("alert").textContent).toContain("Activity failed");
    act(() => vi.advanceTimersByTime(4200));
    expect(screen.queryByRole("alert")).toBeNull();
  });
  it("keeps request and block selection and clears closed request IDs", () => {
    const { result } = renderHook(useRequestSelection);
    act(() => result.current.openRequestDetails("request1"));
    expect(result.current.modal).toBe("request-details");
    expect(result.current.detailRequestId).toBe("request1");
    act(() => result.current.closeRequestDetails());
    expect(result.current.modal).toBeNull();
    expect(result.current.detailRequestId).toBe("");
    act(() => result.current.openBlockDetails("review"));
    expect(result.current.modal).toBe("block");
    expect(result.current.selectedBlockId).toBe("review");
    act(() => result.current.closeModal());
    expect(result.current.modal).toBeNull();
  });
});
