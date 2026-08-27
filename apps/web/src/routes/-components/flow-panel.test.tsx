import { act } from "react";
import ReactDOMClient from "react-dom/client";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { Request } from "./types";

import { RequestList } from "./flow-panel";

const baseRequest: Request = {
  requestId: "req-1234567890",
  workflowId: "TestFlow",
  workflowCommitHash: "commit-1234567890",
  status: "active",
  createdAt: "2026-05-08T00:00:00Z",
  updatedAt: "2026-05-08T00:02:00Z",
  revision: 1,
  context: { customer_id: "customer-1" },
  blocks: {},
  activeExecutions: [
    {
      executionId: "exec-1",
      blockId: "validate",
      status: "active",
      startedAt: "2026-05-08T00:00:00Z",
      updatedAt: "2026-05-08T00:02:00Z",
    },
  ],
};

let cleanup: (() => void) | null = null;

afterEach(() => {
  cleanup?.();
  cleanup = null;
});

describe("request list", () => {
  it("renders compact workflow requests without execution search", async () => {
    const container = document.createElement("div");
    document.body.appendChild(container);
    const root = ReactDOMClient.createRoot(container);

    await act(async () => {
      root.render(
        <RequestList
          activeTab="active"
          counts={{ active: 1, incidents: 0, history: 0 }}
          requests={[baseRequest]}
          isLoading={false}
          total={1}
          page={1}
          pageSize={30}
          requestFilter=""
          onChangeTab={vi.fn()}
          onChangeRequestFilter={vi.fn()}
          onChangePage={vi.fn()}
          onOpenDetails={vi.fn()}
        />,
      );
    });

    expect(container.textContent).toContain("Requests");
    expect(container.textContent).toContain("validate");
    expect(container.textContent).toContain("customer-1");
    expect(container.textContent).not.toContain("Execution Search");

    cleanup = () => {
      act(() => {
        root.unmount();
      });
      container.remove();
    };
  });
});
