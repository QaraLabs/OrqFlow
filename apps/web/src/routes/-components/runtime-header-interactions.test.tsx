import "../../../test/dom";
import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  createMemoryHistory,
  createRootRoute,
  createRouter,
  RouterProvider,
} from "@tanstack/react-router";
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

import { ThemeProvider } from "@/components/theme-provider";
import { TooltipProvider } from "@/components/ui/tooltip";

import { RuntimeHeader } from "./runtime-header";

const clients: QueryClient[] = [];
async function mount(id = "Approval", onChange = vi.fn()) {
  vi.stubGlobal("matchMedia", () => ({
    matches: false,
    addEventListener() {},
    removeEventListener() {},
  }));
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  clients.push(client);
  const route = createRootRoute({
    component: () => (
      <ThemeProvider>
        <TooltipProvider>
          <RuntimeHeader
            selectedWorkflowId={id}
            workflowOptions={[
              { workflowId: "Approval", label: "Approval" },
              { workflowId: "Orders", label: "Orders" },
            ]}
            onChangeWorkflowId={onChange}
          />
        </TooltipProvider>
      </ThemeProvider>
    ),
  });
  const router = createRouter({
    routeTree: route,
    history: createMemoryHistory({ initialEntries: ["/"] }),
  });
  render(
    <QueryClientProvider client={client}>
      <RouterProvider router={router} />
    </QueryClientProvider>,
  );
  await screen.findByRole("button", { name: "Start Request" });
}
afterEach(() => {
  cleanup();
  clients.forEach((client) => client.clear());
  clients.length = 0;
  vi.unstubAllGlobals();
  localStorage.clear();
});

describe("runtime header controls", () => {
  it("starts raw JSON with a trimmed business key and clears successful input", async () => {
    const user = userEvent.setup();
    const fetch = vi
      .fn()
      .mockResolvedValue(
        new Response(JSON.stringify({ requestId: "r1" }), { status: 201 }),
      );
    vi.stubGlobal("fetch", fetch);
    await mount();
    await user.click(
      screen.getByRole<HTMLButtonElement>("button", { name: "Start Request" }),
    );
    const textbox = screen.getByLabelText<HTMLTextAreaElement>("Request JSON");
    fireEvent.change(textbox, { target: { value: "[]" } });
    await user.click(
      within(screen.getByRole("dialog")).getByRole("button", {
        name: "Start Request",
      }),
    );
    expect(
      await screen.findByText("Request input must be a JSON object."),
    ).toBeTruthy();
    expect(fetch).not.toHaveBeenCalled();
    fireEvent.change(textbox, { target: { value: '{"approved":true}' } });
    fireEvent.change(screen.getByLabelText("Business key (optional)"), {
      target: { value: " order-1 " },
    });
    await user.click(
      within(screen.getByRole("dialog")).getByRole("button", {
        name: "Start Request",
      }),
    );
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    expect(String(fetch.mock.calls[0][0])).toContain(
      "/workflows/Approval/requests",
    );
    expect(JSON.parse(fetch.mock.calls[0][1].body)).toEqual({ approved: true });
    expect(fetch.mock.calls[0][1].headers["X-OrqFlow-Business-Key"]).toBe(
      "order-1",
    );
    await user.click(
      screen.getByRole<HTMLButtonElement>("button", { name: "Start Request" }),
    );
    expect(
      screen.getByLabelText<HTMLTextAreaElement>("Request JSON").value,
    ).toBe("{}");
  });
  it("keeps failed request data available and offers dismissal", async () => {
    const user = userEvent.setup();
    vi.stubGlobal(
      "fetch",
      vi
        .fn()
        .mockResolvedValue(
          new Response(
            JSON.stringify({ error: "Input rejected by workflow" }),
            { status: 400 },
          ),
        ),
    );
    await mount();
    await user.click(
      screen.getByRole<HTMLButtonElement>("button", { name: "Start Request" }),
    );
    await user.click(
      within(screen.getByRole("dialog")).getByRole("button", {
        name: "Start Request",
      }),
    );
    expect(await screen.findByText("Input rejected by workflow")).toBeTruthy();
    await user.click(
      screen.getByRole<HTMLButtonElement>("button", { name: "Cancel" }),
    );
    expect(screen.queryByRole("dialog")).toBeNull();
  });
  it("stores and clears the protected API bearer token", async () => {
    const user = userEvent.setup();
    await mount();
    await user.click(
      screen.getByRole<HTMLButtonElement>("button", {
        name: "Configure control token",
      }),
    );
    fireEvent.change(screen.getByLabelText("Bearer token"), {
      target: { value: " test-only-token " },
    });
    await user.click(
      screen.getByRole<HTMLButtonElement>("button", { name: "Save" }),
    );
    expect(localStorage.getItem("orqflow.controlToken")).toBe(
      "test-only-token",
    );
    await user.click(
      screen.getByRole<HTMLButtonElement>("button", {
        name: "Configure control token",
      }),
    );
    await user.click(
      screen.getByRole<HTMLButtonElement>("button", { name: "Clear" }),
    );
    expect(localStorage.getItem("orqflow.controlToken")).toBeNull();
  });
  it("changes workflows and disables starting without an active workflow", async () => {
    const user = userEvent.setup();
    const change = vi.fn();
    await mount("Approval", change);
    await user.click(screen.getByRole("combobox", { name: "Select workflow" }));
    await user.click(await screen.findByRole("option", { name: "Orders" }));
    expect(change).toHaveBeenCalledWith("Orders");
    cleanup();
    await mount("");
    expect(
      screen.getByRole<HTMLButtonElement>("button", { name: "Start Request" })
        .disabled,
    ).toBe(true);
    expect(screen.queryByText("Swagger")).toBeNull();
  });
});
