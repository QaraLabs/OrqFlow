import type { ReactNode } from "react";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import {
  useMigration,
  useMigrationPreview,
  useRequestEvents,
  useSnapshot,
  useTaskAction,
  useTasks,
  useVersionComparison,
  useWorkflowOverview,
  useWorkflowVersions,
} from "./operations";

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
afterEach(() => {
  cleanup();
  clients.forEach((client) => client.clear());
  clients.length = 0;
  vi.unstubAllGlobals();
});
const ok = (data: unknown) =>
  new Response(JSON.stringify(data), {
    status: 200,
    headers: { "Content-Type": "application/json" },
  });

describe("operator operations API integration", () => {
  it("does not fetch incomplete query identifiers", () => {
    const fetch = vi.fn();
    vi.stubGlobal("fetch", fetch);
    renderHook(() => {
      useSnapshot("");
      useWorkflowVersions("");
      useWorkflowOverview("flow", "");
      useVersionComparison("flow", "", "v2");
      useRequestEvents("", 1);
      useTasks("", 1);
    }, provider());
    expect(fetch).not.toHaveBeenCalled();
  });
  it("encodes resource IDs and forwards query scope, pagination and abort signals", async () => {
    const fetch = vi.fn().mockImplementation(() => Promise.resolve(ok({})));
    vi.stubGlobal("fetch", fetch);
    const { result } = renderHook(
      () => ({
        snapshot: useSnapshot("version/one"),
        versions: useWorkflowVersions("flow/a"),
        overview: useWorkflowOverview("flow/a", "version/one"),
        diff: useVersionComparison("flow/a", "v1", "v2"),
        events: useRequestEvents("request/a", 3),
        tasks: useTasks("flow/a", 2),
      }),
      provider(),
    );
    await waitFor(() =>
      expect(
        Object.values(result.current).every((query) => query.isSuccess),
      ).toBe(true),
    );
    const urls = fetch.mock.calls.map(([url]) => new URL(String(url)));
    expect(urls.map((url) => url.pathname)).toEqual(
      expect.arrayContaining([
        "/api/v1/operator/snapshots/version%2Fone",
        "/api/v1/operator/workflows/flow%2Fa/versions",
        "/api/v1/operator/workflows/flow%2Fa/overview",
        "/api/v1/operator/workflows/flow%2Fa/compare",
        "/api/v1/operator/requests/request%2Fa/events",
        "/api/v1/operator/tasks",
      ]),
    );
    expect(
      urls
        .find((url) => url.pathname.endsWith("overview"))
        ?.searchParams.get("snapshotId"),
    ).toBe("version/one");
    expect(
      urls
        .find((url) => url.pathname.endsWith("compare"))
        ?.searchParams.get("from"),
    ).toBe("v1");
    expect(
      urls
        .find((url) => url.pathname.endsWith("compare"))
        ?.searchParams.get("to"),
    ).toBe("v2");
    expect(
      urls
        .find((url) => url.pathname.endsWith("events"))
        ?.searchParams.get("page"),
    ).toBe("3");
    expect(
      urls
        .find((url) => url.pathname.endsWith("events"))
        ?.searchParams.get("pageSize"),
    ).toBe("50");
    expect(
      urls
        .find((url) => url.pathname.endsWith("tasks"))
        ?.searchParams.get("workflowId"),
    ).toBe("flow/a");
    expect(
      urls
        .find((url) => url.pathname.endsWith("tasks"))
        ?.searchParams.get("pageSize"),
    ).toBe("30");
    fetch.mock.calls.forEach(([, init]) =>
      expect(init.signal).toBeInstanceOf(AbortSignal),
    );
  });
  it("caches immutable snapshots independently of selection changes", async () => {
    const fetch = vi
      .fn()
      .mockImplementation((url) =>
        Promise.resolve(
          ok({ snapshotId: new URL(String(url)).pathname.split("/").at(-1) }),
        ),
      );
    vi.stubGlobal("fetch", fetch);
    const { result, rerender } = renderHook(({ id }) => useSnapshot(id), {
      ...provider(),
      initialProps: { id: "v1" },
    });
    await waitFor(() => expect(result.current.data?.snapshotId).toBe("v1"));
    rerender({ id: "v2" });
    await waitFor(() => expect(result.current.data?.snapshotId).toBe("v2"));
    rerender({ id: "v1" });
    await waitFor(() => expect(result.current.data?.snapshotId).toBe("v1"));
    expect(fetch).toHaveBeenCalledTimes(2);
  });
  it("sends preview and migration contracts and invalidates existing queries only after success", async () => {
    const input = {
      targetSnapshotId: "v2",
      mapping: { old: "new" },
      expectedRevision: 12,
    };
    const fetch = vi.fn().mockResolvedValue(ok({ canMigrate: true }));
    vi.stubGlobal("fetch", fetch);
    const context = provider();
    context.client.setQueryData(["request", "request/a"], { revision: 12 });
    const { result } = renderHook(
      () => ({
        preview: useMigrationPreview("request/a"),
        migration: useMigration("request/a"),
      }),
      context,
    );
    await act(async () => {
      await result.current.preview.mutateAsync(input);
    });
    expect(
      context.client.getQueryState(["request", "request/a"])?.isInvalidated,
    ).toBe(false);
    fetch.mockResolvedValueOnce(ok({ revision: 13 }));
    await act(async () => {
      await result.current.migration.mutateAsync(input);
    });
    expect(
      context.client.getQueryState(["request", "request/a"])?.isInvalidated,
    ).toBe(true);
    expect(String(fetch.mock.calls[0][0])).toContain(
      "/requests/request%2Fa/migration/preview",
    );
    expect(String(fetch.mock.calls[1][0])).toContain(
      "/requests/request%2Fa/migration",
    );
    expect(JSON.parse(fetch.mock.calls[1][1].body)).toEqual(input);
  });
  it("claims and completes tasks with revision fencing and invalidates cached lists", async () => {
    const fetch = vi.fn().mockImplementation(() => Promise.resolve(ok({})));
    vi.stubGlobal("fetch", fetch);
    const context = provider();
    context.client.setQueryData(["tasks", "Flow", 1], []);
    const { result } = renderHook(() => useTaskAction(), context);
    await act(async () => {
      await result.current.mutateAsync({
        taskId: "task/a",
        action: "claim",
        expectedRevision: 2,
        assignee: "reviewer",
      });
    });
    expect(String(fetch.mock.calls[0][0])).toContain("/tasks/task%2Fa/claim");
    expect(JSON.parse(fetch.mock.calls[0][1].body)).toEqual({
      expectedRevision: 2,
      assignee: "reviewer",
    });
    expect(
      context.client.getQueryState(["tasks", "Flow", 1])?.isInvalidated,
    ).toBe(true);
    await act(async () => {
      await result.current.mutateAsync({
        taskId: "task/a",
        action: "complete",
        expectedRevision: 3,
        output: { approved: false },
      });
    });
    expect(String(fetch.mock.calls[1][0])).toContain(
      "/tasks/task%2Fa/complete",
    );
    expect(JSON.parse(fetch.mock.calls[1][1].body)).toEqual({
      expectedRevision: 3,
      output: { approved: false },
    });
  });
  it("exposes API errors and preserves cache after rejected mutations", async () => {
    vi.stubGlobal(
      "fetch",
      vi
        .fn()
        .mockImplementation(() =>
          Promise.resolve(
            new Response(
              JSON.stringify({ error: { message: "revision conflict" } }),
              { status: 409 },
            ),
          ),
        ),
    );
    const context = provider();
    context.client.setQueryData(["request", "r1"], { revision: 7 });
    const { result } = renderHook(
      () => ({ snapshot: useSnapshot("v1"), migration: useMigration("r1") }),
      context,
    );
    await waitFor(() =>
      expect(result.current.snapshot.error?.message).toBe("revision conflict"),
    );
    await act(async () => {
      await expect(
        result.current.migration.mutateAsync({
          targetSnapshotId: "v2",
          mapping: {},
          expectedRevision: 6,
        }),
      ).rejects.toThrow("revision conflict");
    });
    expect(context.client.getQueryState(["request", "r1"])?.isInvalidated).toBe(
      false,
    );
  });
});
