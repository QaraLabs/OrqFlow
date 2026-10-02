import "../../../test/dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { Request } from "./types";

import { ExecutionDebugger } from "./execution-debugger";

const request: Request = {
  requestId: "request-1",
  workflowId: "Approval",
  workflowSnapshotId: "pinned-v1",
  workflowCommitHash: "commit1",
  revision: 1,
  status: "active",
  createdAt: "2026-01-01",
  updatedAt: "2026-01-01",
  context: { business: "process-data" },
  blocks: {},
  activeExecutions: [
    {
      executionId: "parent",
      blockId: "subprocess",
      status: "waiting",
      startedAt: "2026-01-01",
      updatedAt: "2026-01-01",
    },
    {
      executionId: "child",
      parentExecutionId: "parent",
      blockId: "review",
      status: "waiting",
      activationSequence: 3,
      localVariables: { branch: "local-data" },
      activityVariables: { approval: "activity-data" },
      startedAt: "2026-01-01",
      updatedAt: "2026-01-01",
    },
    {
      executionId: "watcher",
      blockId: "timeout",
      status: "waiting",
      scopeInterruptId: "boundary",
      startedAt: "2026-01-01",
      updatedAt: "2026-01-01",
    },
  ],
};
const events = [
  {
    eventId: "event1",
    executionId: "child",
    type: "step_activated",
    message: "Review entered",
    payload: { blockId: "review" },
    occurredAt: "2026-01-01T00:00:00Z",
  },
  {
    eventId: "event2",
    executionId: "parent",
    type: "gateway_routed",
    message: "Selected shipping branch",
    occurredAt: "2026-01-01T00:00:01Z",
  },
];
const clients: QueryClient[] = [];
function mount(value: Request = request) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false } },
  });
  clients.push(client);
  return render(
    <QueryClientProvider client={client}>
      <ExecutionDebugger request={value} />
    </QueryClientProvider>,
  );
}
const ok = (data: unknown) =>
  new Response(JSON.stringify(data), { status: 200 });
afterEach(() => {
  cleanup();
  clients.forEach((client) => client.clear());
  clients.length = 0;
  vi.unstubAllGlobals();
});

describe("execution debugger", () => {
  it("loads the pinned graph and exposes scoped values only on demand", async () => {
    const user = userEvent.setup();
    const fetch = vi.fn().mockImplementation((url) =>
      Promise.resolve(
        ok(
          String(url).includes("snapshots")
            ? {
                definition: {
                  blocks: [{ id: "review", title: "Review", kind: "receive" }],
                  scopes: [],
                },
              }
            : { items: events, total: 2, page: 1, pageSize: 50 },
        ),
      ),
    );
    vi.stubGlobal("fetch", fetch);
    mount();
    expect(screen.getByText("Snapshot pinned-v1")).toBeTruthy();
    await waitFor(() =>
      expect(screen.queryByText("Loading pinned graph…")).toBeNull(),
    );
    expect(
      fetch.mock.calls.some(([url]) =>
        String(url).endsWith("/snapshots/pinned-v1"),
      ),
    ).toBe(true);
    fireEvent.click(await screen.findByLabelText(/Review.*block with/));
    await user.click(
      screen.getByRole("tab", { name: "Executions & variables" }),
    );
    expect(screen.queryByText(/process-data/)).toBeNull();
    expect(
      screen.getByRole("button", { name: /timeout.*boundary watcher/ }),
    ).toBeTruthy();
    await user.click(screen.getByRole("button", { name: /review · waiting/ }));
    expect(
      screen.getByText("Execution child · activation 3 · parent parent"),
    ).toBeTruthy();
    await user.click(
      screen.getByRole("button", { name: "Show variable values" }),
    );
    expect(screen.getByText(/process-data/)).toBeTruthy();
    expect(screen.getByText(/local-data/)).toBeTruthy();
    expect(screen.getByText(/activity-data/)).toBeTruthy();
    await user.click(
      screen.getByRole("button", { name: "Hide variable values" }),
    );
    expect(screen.queryByText(/activity-data/)).toBeNull();
    await user.click(screen.getByRole("button", { name: "Process scope" }));
    expect(screen.queryByText(/Execution child/)).toBeNull();
  });
  it("filters event history by text and execution and paginates persisted events", async () => {
    const user = userEvent.setup();
    const fetch = vi.fn().mockImplementation((url) => {
      const parsed = new URL(String(url));
      return Promise.resolve(
        ok(
          parsed.pathname.includes("snapshots")
            ? { definition: { blocks: [] } }
            : {
                items: parsed.searchParams.get("page") === "2" ? [] : events,
                total: 51,
                page: Number(parsed.searchParams.get("page")),
                pageSize: 50,
              },
        ),
      );
    });
    vi.stubGlobal("fetch", fetch);
    mount();
    await user.click(screen.getByRole("tab", { name: "Event history" }));
    await screen.findByText("Review entered");
    fireEvent.change(screen.getByLabelText("Filter this page of events"), {
      target: { value: "shipping" },
    });
    expect(screen.queryByText("Review entered")).toBeNull();
    expect(screen.getByText("Selected shipping branch")).toBeTruthy();
    fireEvent.change(screen.getByLabelText("Filter this page of events"), {
      target: { value: "" },
    });
    await user.click(screen.getByRole("button", { name: "child" }));
    expect(screen.queryByText("Selected shipping branch")).toBeNull();
    await user.click(screen.getByText("Event data"));
    expect(screen.getByText(/"blockId": "review"/)).toBeTruthy();
    await user.click(
      screen.getByRole("button", { name: "Show events from all executions" }),
    );
    expect(screen.getByText("Selected shipping branch")).toBeTruthy();
    await user.click(screen.getByRole("button", { name: "Next" }));
    await screen.findByText("No matching events on this page.");
    expect(screen.getByText("Page 2 · 51 events")).toBeTruthy();
    await user.click(screen.getByRole("button", { name: "Previous" }));
    await screen.findByText("Review entered");
  });
  it("surfaces graph and event errors instead of silently hiding API failures", async () => {
    const user = userEvent.setup();
    vi.stubGlobal(
      "fetch",
      vi.fn().mockImplementation((url) =>
        Promise.resolve(
          new Response(
            JSON.stringify({
              error: String(url).includes("snapshots")
                ? "Snapshot unavailable"
                : "History unavailable",
            }),
            { status: 503 },
          ),
        ),
      ),
    );
    mount();
    expect(await screen.findByText("Snapshot unavailable")).toBeTruthy();
    expect(screen.getByText("Graph unavailable")).toBeTruthy();
    await user.click(screen.getByRole("tab", { name: "Event history" }));
    expect(await screen.findByText("History unavailable")).toBeTruthy();
  });
  it("handles legacy requests without a snapshot and missing scope values", async () => {
    const user = userEvent.setup();
    vi.stubGlobal(
      "fetch",
      vi
        .fn()
        .mockResolvedValue(ok({ items: [], total: 0, page: 1, pageSize: 50 })),
    );
    mount({ ...request, workflowSnapshotId: undefined });
    expect(screen.getByText("Snapshot unavailable")).toBeTruthy();
    await user.click(
      screen.getByRole("tab", { name: "Executions & variables" }),
    );
    await user.click(
      screen.getByRole("button", { name: "subprocess · waiting" }),
    );
    expect(screen.getByText("Execution parent · activation 1")).toBeTruthy();
    await user.click(
      screen.getByRole("button", { name: "Show variable values" }),
    );
    expect(screen.getAllByText("{}")).toHaveLength(2);
  });
});
