import type { ReactNode } from "react";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { Request, WorkflowSnapshot } from "./types";

import { useOperatorRuntime } from "./use-operator-runtime";

const snapshot = (
  workflowId: string,
  snapshotId: string,
): WorkflowSnapshot => ({
  snapshotId,
  commitHash: snapshotId,
  revision: 1,
  lifecycle: "active",
  publishedAt: "2026-01-01",
  definition: {
    name: workflowId,
    blocks: [{ id: snapshotId, title: snapshotId, kind: "receive" }],
  },
});
const request: Request = {
  requestId: "r1",
  workflowId: "A",
  workflowSnapshotId: "a1",
  workflowCommitHash: "a1",
  status: "active",
  revision: 5,
  createdAt: "2026-01-01",
  updatedAt: "2026-01-01",
  context: {},
  blocks: {},
  activeExecutions: [],
};
const active = [snapshot("A", "a2"), snapshot("B", "b1")];
const clients: QueryClient[] = [];
function provider() {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  clients.push(client);
  return {
    client,
    wrapper: ({ children }: { children: ReactNode }) => (
      <QueryClientProvider client={client}>{children}</QueryClientProvider>
    ),
  };
}
const ok = (value: unknown) =>
  new Response(JSON.stringify(value), { status: 200 });
function fakeAPI() {
  const fetch = vi.fn().mockImplementation((url, init) => {
    const parsed = new URL(String(url));
    const path = parsed.pathname;
    if (init.method === "POST") return Promise.resolve(ok({}));
    if (path === "/api/v1/workflows") return Promise.resolve(ok(active));
    if (path === "/api/v1/operator/jobs") return Promise.resolve(ok([]));
    if (path === "/api/v1/operator/requests")
      return Promise.resolve(ok([request]));
    if (path.endsWith("/search"))
      return Promise.resolve(
        ok({
          items: [request],
          total: 151,
          page: Number(parsed.searchParams.get("page")),
          pageSize: 30,
        }),
      );
    if (path === "/api/v1/requests/r1")
      return Promise.resolve(ok({ ...request, context: { detail: true } }));
    if (path.endsWith("/versions"))
      return Promise.resolve(
        ok(
          path.includes("/A/")
            ? [snapshot("A", "a1"), snapshot("A", "a2")]
            : [snapshot("B", "b1")],
        ),
      );
    if (path.endsWith("/overview"))
      return Promise.resolve(
        ok({
          counts: { active: 151, incidents: 4, history: 180 },
          activity: [
            {
              blockId: parsed.searchParams.get("snapshotId"),
              active: 10,
              waiting: 2,
              incidents: 4,
            },
          ],
          snapshots: [{ snapshotId: "a1", count: 20 }],
        }),
      );
    throw new Error(`Unexpected API ${path}`);
  });
  vi.stubGlobal("fetch", fetch);
  return fetch;
}
afterEach(() => {
  cleanup();
  clients.forEach((client) => client.clear());
  clients.length = 0;
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
  localStorage.clear();
});

describe("operator runtime selection", () => {
  it("uses aggregate counts beyond the latest100 sample and pins an explicitly selected old snapshot", async () => {
    const fetch = fakeAPI();
    const { result } = renderHook(
      () => useOperatorRuntime({ detailRequestId: "r1" }),
      provider(),
    );
    await waitFor(() => expect(result.current.counts.active).toBe(151));
    expect(result.current.allRequests).toHaveLength(1);
    expect(result.current.detailRequest?.context).toEqual({ detail: true });
    expect(result.current.workflowSnapshot?.snapshotId).toBe("a2");
    act(() => result.current.setSelectedSnapshotId("a1"));
    await waitFor(() =>
      expect(result.current.workflowSnapshot?.snapshotId).toBe("a1"),
    );
    expect(result.current.workflow?.blocks[0].id).toBe("a1");
    await waitFor(() =>
      expect(
        result.current.tokens.every((token) => token.blockId === "a1"),
      ).toBe(true),
    );
    const oldOverview = fetch.mock.calls.find(
      ([url]) =>
        String(url).includes("overview") &&
        new URL(String(url)).searchParams.get("snapshotId") === "a1",
    );
    expect(oldOverview).toBeTruthy();
    act(() => {
      result.current.setRequestPage(3);
      result.current.changeWorkflowId("B");
    });
    await waitFor(() =>
      expect(result.current.workflowSnapshot?.snapshotId).toBe("b1"),
    );
    expect(result.current.requestPage).toBe(1);
    expect(localStorage.getItem("orqflow.operator.workflowId")).toBe("B");
  });
  it("respects stored workflow and resets pagination when filtering or changing tabs", async () => {
    localStorage.setItem("orqflow.operator.workflowId", "B");
    const fetch = fakeAPI();
    const { result } = renderHook(
      () => useOperatorRuntime({ detailRequestId: "" }),
      provider(),
    );
    await waitFor(() =>
      expect(result.current.workflowSnapshot?.snapshotId).toBe("b1"),
    );
    act(() => result.current.setRequestPage(4));
    await waitFor(() =>
      expect(result.current.pagedRequests.data?.page).toBe(4),
    );
    act(() => result.current.changeRequestFilter("order-123"));
    await waitFor(() =>
      expect(result.current.pagedRequests.data?.page).toBe(1),
    );
    expect(result.current.requestFilter).toBe("order-123");
    act(() => {
      result.current.setRequestPage(2);
      result.current.changeRequestTab("incidents");
    });
    await waitFor(() =>
      expect(result.current.pagedRequests.isSuccess).toBe(true),
    );
    expect(result.current.requestTab).toBe("incidents");
    expect(result.current.requestPage).toBe(1);
    expect(
      fetch.mock.calls.some(
        ([url]) =>
          new URL(String(url)).searchParams.get("requestSearch") ===
          "order-123",
      ),
    ).toBe(true);
    expect(
      fetch.mock.calls.some(([url]) =>
        String(url).endsWith("/api/v1/requests/"),
      ),
    ).toBe(false);
  });
  it("sends fenced cancellation/restart and custom message payload contracts", async () => {
    const fetch = fakeAPI();
    const { result } = renderHook(
      () => useOperatorRuntime({ detailRequestId: "r1" }),
      provider(),
    );
    await waitFor(() => expect(result.current.detailRequest).toBeTruthy());
    act(() => result.current.restartRequest(request));
    expect(
      fetch.mock.calls.filter(([, init]) => init.method === "POST"),
    ).toHaveLength(0);
    act(() => result.current.cancelRequest(request));
    await waitFor(() =>
      expect(fetch.mock.calls.some(([, init]) => init.method === "POST")).toBe(
        true,
      ),
    );
    const cancel = fetch.mock.calls.find(([, init]) => init.method === "POST");
    expect(JSON.parse(cancel![1].body)).toEqual({
      action: "cancel",
      expectedRevision: 5,
    });
    act(() =>
      result.current.restartRequest({
        ...request,
        incident: {
          executionId: "exec1",
          blockId: "review",
          reason: "failure",
          createdAt: "2026-01-01",
        },
      }),
    );
    await waitFor(() =>
      expect(
        fetch.mock.calls.filter(([, init]) => init.method === "POST"),
      ).toHaveLength(2),
    );
    const restart = fetch.mock.calls.filter(
      ([, init]) => init.method === "POST",
    )[1];
    expect(JSON.parse(restart[1].body)).toEqual({
      action: "restart",
      expectedRevision: 5,
      executionId: "exec1",
      blockId: "review",
    });
    await act(async () => {
      await result.current.sendRequestMessage(request, "exec1", "decision", {
        approved: false,
      });
    });
    const message = fetch.mock.calls.find(([url]) =>
      String(url).includes("/messages/"),
    );
    expect(JSON.parse(message![1].body)).toEqual({
      payload: { approved: false },
    });
  });
  it("surfaces scoped aggregation failures and falls back safely when browser storage is unavailable", async () => {
    vi.spyOn(Storage.prototype, "getItem").mockImplementation(() => {
      throw new Error("Storage denied");
    });
    vi.spyOn(Storage.prototype, "setItem").mockImplementation(() => {
      throw new Error("Storage denied");
    });
    const fetch = fakeAPI();
    const handler = fetch.getMockImplementation()!;
    fetch.mockImplementation((url, init) =>
      String(url).includes("overview")
        ? Promise.resolve(
            new Response(JSON.stringify({ error: "Counts unavailable" }), {
              status: 503,
            }),
          )
        : handler(url, init),
    );
    const { result } = renderHook(
      () => useOperatorRuntime({ detailRequestId: "" }),
      provider(),
    );
    await waitFor(() =>
      expect(result.current.syncErrorNotice?.message).toBe(
        "Activity refresh failed. Counts unavailable",
      ),
    );
    expect(result.current.counts).toEqual({
      active: 0,
      incidents: 0,
      history: 0,
    });
    expect(result.current.tokens).toEqual([]);
  });
});
