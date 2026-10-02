import "../../../test/dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { RouterProvider } from "@tanstack/react-router";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
  within,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, describe, expect, it, vi } from "vitest";

import { createAppRouter } from "@/router";

import type { Request, WorkflowSnapshot } from "./types";

const snapshot: WorkflowSnapshot = {
  snapshotId: "v2",
  commitHash: "commit",
  revision: 2,
  lifecycle: "active",
  publishedAt: "2026-01-01",
  definition: {
    name: "Approval",
    blocks: [
      { id: "review", title: "Review", kind: "receive", topic: "decision" },
    ],
  },
};
const request: Request = {
  requestId: "request1",
  workflowId: "Approval",
  workflowSnapshotId: "v2",
  workflowCommitHash: "commit",
  status: "active",
  revision: 1,
  createdAt: "2026-01-01",
  updatedAt: "2026-01-01",
  context: {},
  blocks: {},
  activeExecutions: [
    {
      executionId: "execution1",
      blockId: "review",
      status: "waiting",
      waitingTopic: "decision",
      startedAt: "2026-01-01",
      updatedAt: "2026-01-01",
    },
  ],
};
const clients: QueryClient[] = [];
const ok = (value: unknown) =>
  new Response(JSON.stringify(value), { status: 200 });
function api(empty = false) {
  const fetch = vi.fn().mockImplementation((url, init) => {
    const parsed = new URL(String(url));
    const path = parsed.pathname;
    if (init.method === "POST") return Promise.resolve(ok({}));
    if (path === "/api/v1/workflows")
      return Promise.resolve(ok(empty ? [] : [snapshot]));
    if (path === "/api/v1/operator/requests")
      return Promise.resolve(ok([request]));
    if (path === "/api/v1/operator/jobs") return Promise.resolve(ok([]));
    if (path === "/api/v1/operator/tasks")
      return Promise.resolve(
        ok({
          items: [
            {
              taskId: "task1",
              requestId: "request1",
              executionId: "execution1",
              workflowId: "Approval",
              workflowSnapshotId: "v2",
              blockId: "review",
              topic: "decision",
              title: "Human review",
              revision: 1,
            },
          ],
          total: 1,
          page: 1,
          pageSize: 30,
        }),
      );
    if (path.endsWith("versions")) return Promise.resolve(ok([snapshot]));
    if (path.endsWith("overview"))
      return Promise.resolve(
        ok({
          counts: { active: 125, incidents: 1, history: 250 },
          activity: [
            { blockId: "review", active: 4, waiting: 3, incidents: 1 },
          ],
          snapshots: [{ snapshotId: "v2", count: 125 }],
        }),
      );
    if (path.endsWith("search"))
      return Promise.resolve(
        ok({
          items: [request],
          total: 125,
          page: Number(parsed.searchParams.get("page")),
          pageSize: 30,
        }),
      );
    if (path === "/api/v1/requests/request1")
      return Promise.resolve(ok(request));
    if (path.includes("snapshots")) return Promise.resolve(ok(snapshot));
    if (path.endsWith("events"))
      return Promise.resolve(
        ok({ items: [], total: 0, page: 1, pageSize: 50 }),
      );
    throw new Error(`Unhandled ${path}`);
  });
  vi.stubGlobal("fetch", fetch);
  return fetch;
}
async function mount(path = "/") {
  vi.stubGlobal("matchMedia", () => ({
    matches: false,
    addEventListener() {},
    removeEventListener() {},
  }));
  window.history.replaceState({}, "", path);
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  clients.push(client);
  const router = createAppRouter(client);
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  );
  await screen.findByText("OrqFlow");
  return { router, client };
}
afterEach(() => {
  cleanup();
  clients.forEach((client) => client.clear());
  clients.length = 0;
  vi.unstubAllGlobals();
  localStorage.clear();
  window.history.replaceState({}, "", "/");
});

describe("operator console integration", () => {
  it("connects aggregate graph activity, paginated request controls and pinned request debugging", async () => {
    const user = userEvent.setup();
    const fetch = api();
    await mount();
    await screen.findByRole("button", { name: "Open request request1" });
    expect(
      await screen.findByRole("tab", { name: /Active.*125/ }),
    ).toBeTruthy();
    await user.click(screen.getByRole("button", { name: "Next" }));
    await waitFor(() =>
      expect(
        fetch.mock.calls.some(
          ([url]) => new URL(String(url)).searchParams.get("page") === "2",
        ),
      ).toBe(true),
    );
    fireEvent.change(
      screen.getByLabelText("Filter by request id, customer, or status"),
      { target: { value: "order" } },
    );
    await waitFor(() =>
      expect(
        fetch.mock.calls.some(
          ([url]) =>
            new URL(String(url)).searchParams.get("requestSearch") === "order",
        ),
      ).toBe(true),
    );
    await user.click(screen.getByRole("tab", { name: /Incidents.*1/ }));
    await user.click(
      screen.getByRole("button", { name: "Open request request1" }),
    );
    const dialog = await screen.findByRole("dialog", {
      name: "Request Details",
    });
    expect(within(dialog).getByText("Execution debugger")).toBeTruthy();
    expect(within(dialog).getByText("Snapshot v2")).toBeTruthy();
    fireEvent.change(within(dialog).getByLabelText("Message payload (JSON)"), {
      target: { value: '{"approved":false}' },
    });
    await user.click(
      within(dialog).getByRole("button", { name: "Send message" }),
    );
    await waitFor(() =>
      expect(
        fetch.mock.calls.some(([url]) =>
          String(url).includes("messages/decision"),
        ),
      ).toBe(true),
    );
    await user.click(
      within(dialog).getByRole("button", { name: /Open cancel confirmation/ }),
    );
    await user.click(
      screen.getByRole("button", { name: "Confirm cancel request request1" }),
    );
    await waitFor(() =>
      expect(
        fetch.mock.calls.some(([url]) => String(url).endsWith("/actions")),
      ).toBe(true),
    );
    await user.click(within(dialog).getByRole("button", { name: "Close" }));
    fireEvent.click(screen.getByLabelText(/Review.*block with/));
    expect(await screen.findByRole("dialog", { name: "Review" })).toBeTruthy();
  }, 15000);
  it("opens a request from human task workspace and navigates to job queue", async () => {
    const user = userEvent.setup();
    api();
    await mount();
    await user.click(screen.getByRole("tab", { name: "Human tasks" }));
    await screen.findByText("Human review");
    await user.click(screen.getByRole("button", { name: "Inspect request" }));
    await screen.findByRole("dialog", { name: "Request Details" });
    await user.click(screen.getByRole("button", { name: "Close" }));
    await user.click(screen.getByRole("link", { name: "Jobs" }));
    expect(await screen.findByText("Service Jobs")).toBeTruthy();
    expect(
      screen.getByText("No service jobs in the current queue."),
    ).toBeTruthy();
  });
  it("shows the awaiting-workflow state", async () => {
    api(true);
    await mount();
    expect(await screen.findByText("No workflow deployed")).toBeTruthy();
    expect(
      screen.getByText("Choose a workflow to inspect its graph"),
    ).toBeTruthy();
  });
});

// Exercise our routing and specification selection without Swagger's external renderer.
vi.mock("swagger-ui-react", () => ({
  default: ({ url }: { url: string }) => (
    <div aria-label="Swagger specification">{url}</div>
  ),
}));
describe("workflow API reference routes", () => {
  it("loads the selected workflow specification and changes route search with the selector", async () => {
    const user = userEvent.setup();
    const fetch = api();
    const base = fetch.getMockImplementation()!;
    fetch.mockImplementation((url, init) =>
      new URL(String(url)).pathname === "/api/v1/workflows"
        ? Promise.resolve(
            ok([
              snapshot,
              {
                ...snapshot,
                snapshotId: "other",
                definition: { ...snapshot.definition, name: "Other" },
              },
            ]),
          )
        : base(url, init),
    );
    await mount("/swagger?workflowId=Approval");
    expect(
      await screen.findByLabelText("Swagger specification"),
    ).toHaveProperty("textContent", "/api/v1/openapi.json?workflowId=Approval");
    await user.click(screen.getByRole("combobox", { name: "Select workflow" }));
    await user.click(await screen.findByRole("option", { name: "Other" }));
    await waitFor(() =>
      expect(screen.getByLabelText("Swagger specification").textContent).toBe(
        "/api/v1/openapi.json?workflowId=Other",
      ),
    );
  });
  it("handles an unavailable workflow and an empty registry", async () => {
    api(true);
    await mount("/swagger?workflowId=missing");
    expect(await screen.findByText("No workflow available")).toBeTruthy();
  });
  it("surfaces API failures", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(JSON.stringify({ error: "Registry unavailable" }), {
          status: 503,
        }),
      ),
    );
    await mount("/swagger");
    expect(await screen.findByText("Unable to load workflows")).toBeTruthy();
    expect(screen.getByText("Registry unavailable")).toBeTruthy();
  });
});
