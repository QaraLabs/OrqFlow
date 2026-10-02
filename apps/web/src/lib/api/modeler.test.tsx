import type { ReactNode } from "react";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import { act, cleanup, renderHook, waitFor } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";

import { createBlankDefinition } from "@/routes/-components/modeler/modeler-state";

import {
  useDeployModelerWorkflowMutation,
  useImportWorkflowMutation,
  useValidateWorkflowMutation,
} from "./modeler";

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

function response(data: unknown, status = 200) {
  return new Response(JSON.stringify(data), {
    status,
    headers: { "Content-Type": "application/json" },
  });
}

describe("modeler API integration", () => {
  it("imports source unchanged and returns the definition, accounting report and issues", async () => {
    const definition = createBlankDefinition();
    const imported = {
      valid: false,
      definition,
      report: { imported: ["start"], unsupported: ["script-task"] },
      issues: [
        {
          code: "unsupported",
          path: "blocks.script",
          id: "script-task",
          message: "Unsupported script",
        },
      ],
    };
    const fetch = vi.fn().mockResolvedValue(response(imported));
    vi.stubGlobal("fetch", fetch);
    const context = provider();
    context.client.setQueryData(["workflows"], [{ workflowId: "Existing" }]);
    const { result } = renderHook(() => useImportWorkflowMutation(), context);
    const input = {
      filename: "order.bpmn",
      content: '<definitions>\n  <process id="order"/>\n</definitions>',
    };
    await act(async () => {
      expect(await result.current.mutateAsync(input)).toEqual(imported);
    });
    expect(new URL(String(fetch.mock.calls[0][0])).pathname).toBe(
      "/api/v1/modeler/import",
    );
    expect(fetch.mock.calls[0][1].method).toBe("POST");
    expect(JSON.parse(fetch.mock.calls[0][1].body)).toEqual(input);
    expect(context.client.getQueryState(["workflows"])?.isInvalidated).toBe(
      false,
    );
  });

  it("validates the complete editable graph and preserves executable properties", async () => {
    const definition = createBlankDefinition();
    definition.blocks[0].outgoing![0].condition = "= approved";
    definition.scopes = [{ id: "approval", blocks: ["start"], interrupts: [] }];
    const validation = {
      valid: false,
      issues: [
        {
          code: "expression",
          path: "blocks.start.outgoing",
          message: "Unknown approved variable",
        },
      ],
    };
    const fetch = vi.fn().mockResolvedValue(response(validation));
    vi.stubGlobal("fetch", fetch);
    const { result } = renderHook(
      () => useValidateWorkflowMutation(),
      provider(),
    );
    await act(async () => {
      expect(await result.current.mutateAsync(definition)).toEqual(validation);
    });
    expect(new URL(String(fetch.mock.calls[0][0])).pathname).toBe(
      "/api/v1/modeler/validate",
    );
    expect(JSON.parse(fetch.mock.calls[0][1].body)).toEqual({ definition });
  });

  it("deploys native JSON with activation and invalidates every workflow list after success", async () => {
    const definition = { ...createBlankDefinition(), name: "Order Approval" };
    const deployment = {
      status: "activated",
      snapshot: {
        snapshotId: "snapshot-2",
        revision: 2,
        shortCommitHash: "abcdef",
      },
    };
    let resolveFetch!: (value: Response) => void;
    const fetch = vi.fn().mockImplementation(
      () =>
        new Promise<Response>((resolve) => {
          resolveFetch = resolve;
        }),
    );
    vi.stubGlobal("fetch", fetch);
    const context = provider();
    context.client.setQueryData(["workflows"], ["old"]);
    context.client.setQueryData(["workflows", "filtered"], ["old"]);
    context.client.setQueryData(["snapshot", "snapshot-1"], { revision: 1 });
    const affectedKeys = [
      ["versions", definition.name],
      ["overview", definition.name, "snapshot-1"],
      ["overview", definition.name, "snapshot-2"],
    ];
    const retainedKeys = [
      ["versions", "Other"],
      ["overview", "Other", "snapshot-3"],
    ];
    [...affectedKeys, ...retainedKeys].forEach((key) =>
      context.client.setQueryData(key, { revision: 1 }),
    );
    const { result } = renderHook(
      () => useDeployModelerWorkflowMutation(),
      context,
    );
    let mutation!: Promise<unknown>;
    act(() => {
      mutation = result.current.mutateAsync(definition);
    });
    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(1));
    expect(context.client.getQueryState(["workflows"])?.isInvalidated).toBe(
      false,
    );
    affectedKeys.forEach((key) =>
      expect(context.client.getQueryState(key)?.isInvalidated).toBe(false),
    );
    await act(async () => {
      resolveFetch(response(deployment));
      expect(await mutation).toEqual(deployment);
    });
    expect(new URL(String(fetch.mock.calls[0][0])).pathname).toBe(
      "/api/v1/deployments",
    );
    expect(JSON.parse(fetch.mock.calls[0][1].body)).toEqual({
      activate: true,
      source: {
        type: "local",
        path: "Order Approval.orq.json",
        content: JSON.stringify(definition),
      },
    });
    expect(context.client.getQueryState(["workflows"])?.isInvalidated).toBe(
      true,
    );
    expect(
      context.client.getQueryState(["workflows", "filtered"])?.isInvalidated,
    ).toBe(true);
    expect(
      context.client.getQueryState(["snapshot", "snapshot-1"])?.isInvalidated,
    ).toBe(false);
    affectedKeys.forEach((key) =>
      expect(context.client.getQueryState(key)?.isInvalidated).toBe(true),
    );
    retainedKeys.forEach((key) =>
      expect(context.client.getQueryState(key)?.isInvalidated).toBe(false),
    );
  });

  it.each(["import", "validate", "deploy"] as const)(
    "exposes %s errors without invalidating the active workflow cache",
    async (operation) => {
      const fetch = vi.fn().mockResolvedValue(
        response(
          {
            error: {
              code: "invalid_graph",
              message: "Executable block is unsupported",
            },
          },
          422,
        ),
      );
      vi.stubGlobal("fetch", fetch);
      const context = provider();
      context.client.setQueryData(["workflows"], [{ workflowId: "Pinned" }]);
      context.client.setQueryData(
        ["versions", "NewWorkflow"],
        [{ revision: 1 }],
      );
      context.client.setQueryData(["overview", "NewWorkflow", "snapshot-1"], {
        count: 3,
      });
      const { result } = renderHook(
        () => ({
          import: useImportWorkflowMutation(),
          validate: useValidateWorkflowMutation(),
          deploy: useDeployModelerWorkflowMutation(),
        }),
        context,
      );
      await act(async () => {
        const mutation =
          operation === "import"
            ? result.current.import.mutateAsync({
                filename: "bad.bpmn",
                content: "bad",
              })
            : result.current[operation].mutateAsync(createBlankDefinition());
        await expect(mutation).rejects.toThrow(
          "Executable block is unsupported",
        );
      });
      await waitFor(() =>
        expect(result.current[operation].error?.message).toBe(
          "Executable block is unsupported",
        ),
      );
      expect(context.client.getQueryState(["workflows"])?.isInvalidated).toBe(
        false,
      );
      expect(
        context.client.getQueryState(["versions", "NewWorkflow"])
          ?.isInvalidated,
      ).toBe(false);
      expect(
        context.client.getQueryState(["overview", "NewWorkflow", "snapshot-1"])
          ?.isInvalidated,
      ).toBe(false);
      expect(context.client.getQueryData(["workflows"])).toEqual([
        { workflowId: "Pinned" },
      ]);
      expect(fetch).toHaveBeenCalledTimes(1);
    },
  );
});
