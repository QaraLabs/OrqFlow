import "../../../test/dom";
import type { ReactElement } from "react";

import { QueryClient, QueryClientProvider } from "@tanstack/react-query";
import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { HumanTask } from "@/lib/api/operations";

import type { Request, WorkflowSnapshot } from "./types";

import { TaskWorkspace } from "./task-workspace";
import { DiffView, RequestMigration, VersionComparison } from "./version-panel";

const snapshots: WorkflowSnapshot[] = [1, 2].map((revision) => ({
  snapshotId: `v${revision}`,
  commitHash: `commit${revision}`,
  revision,
  lifecycle: "active",
  definition: { name: "Approval", blocks: [] },
  publishedAt: "2026-01-01T00:00:00Z",
}));
const request: Request = {
  requestId: "request-1",
  workflowId: "Approval",
  workflowSnapshotId: "v1",
  workflowCommitHash: "commit1",
  revision: 4,
  status: "active",
  createdAt: "2026-01-01",
  updatedAt: "2026-01-01",
  context: {},
  blocks: {},
  activeExecutions: [],
};
const task: HumanTask = {
  taskId: "task-1",
  requestId: "request-1",
  executionId: "exec-1",
  workflowId: "Approval",
  workflowSnapshotId: "v1",
  blockId: "review",
  topic: "approve",
  title: "Review order",
  candidateGroups: ["reviewers"],
  formKey: "order-form",
  dueAt: "2026-02-01",
  revision: 4,
};
const diff = {
  executableChanged: true,
  presentationChanged: true,
  changes: [
    {
      path: "blocks.review.topic",
      kind: "modified",
      before: "old",
      after: "new",
    },
  ],
};
const clients: QueryClient[] = [];
function mount(component: ReactElement) {
  const client = new QueryClient({
    defaultOptions: { queries: { retry: false }, mutations: { retry: false } },
  });
  clients.push(client);
  return {
    ...render(
      <QueryClientProvider client={client}>{component}</QueryClientProvider>,
    ),
    client,
  };
}
const ok = (data: unknown) =>
  new Response(JSON.stringify(data), { status: 200 });
beforeEach(() => {
  Element.prototype.scrollIntoView = vi.fn();
});
afterEach(() => {
  cleanup();
  clients.forEach((client) => client.clear());
  clients.length = 0;
  vi.unstubAllGlobals();
});

describe("version and migration panels", () => {
  it("shows semantic and presentation differences including values", () => {
    mount(<DiffView diff={diff} />);
    expect(screen.getByText("Execution changes")).toBeTruthy();
    expect(screen.getByText("Presentation changes")).toBeTruthy();
    expect(screen.getByText(/blocks.review.topic/)).toBeTruthy();
    fireEvent.click(screen.getByText(/blocks.review.topic/));
    expect(screen.getByText('"old"')).toBeTruthy();
    expect(screen.getByText('"new"')).toBeTruthy();
  });
  it("shows an empty semantic comparison", () => {
    mount(
      <DiffView
        diff={{
          executableChanged: false,
          presentationChanged: false,
          changes: [],
        }}
      />,
    );
    expect(screen.getByText("No executable changes")).toBeTruthy();
    expect(screen.getByText("No changes.")).toBeTruthy();
  });
  it("only requests comparisons when opened and supports selecting and closing versions", async () => {
    const user = userEvent.setup();
    const fetch = vi.fn().mockImplementation(() => Promise.resolve(ok(diff)));
    vi.stubGlobal("fetch", fetch);
    mount(
      <VersionComparison
        workflowId="Approval"
        snapshots={snapshots}
        currentId="v2"
      />,
    );
    expect(fetch).not.toHaveBeenCalled();
    await user.click(
      screen.getByRole<HTMLButtonElement>("button", {
        name: "Compare versions",
      }),
    );
    expect(await screen.findByText("Execution changes")).toBeTruthy();
    expect(
      new URL(String(fetch.mock.calls[0][0])).searchParams.get("from"),
    ).toBe("v1");
    await user.click(screen.getByRole("combobox", { name: "From version" }));
    await user.click(await screen.findByRole("option", { name: /Revision 2/ }));
    await waitFor(() => expect(fetch).toHaveBeenCalledTimes(2));
    expect(
      new URL(String(fetch.mock.calls[1][0])).searchParams.get("from"),
    ).toBe("v2");
    await user.click(
      screen.getByRole<HTMLButtonElement>("button", { name: "Close" }),
    );
    expect(screen.queryByRole("dialog")).toBeNull();
  });
  it("validates mappings and requires a preview of the unchanged revision and input before migration", async () => {
    const fetch = vi.fn().mockImplementation((url, init) => {
      const path = new URL(String(url)).pathname;
      if (path.endsWith("versions")) return Promise.resolve(ok(snapshots));
      if (path.endsWith("preview"))
        return Promise.resolve(
          ok({
            sourceSnapshotId: "v1",
            targetSnapshotId: "v2",
            expectedRevision: 4,
            canMigrate: true,
            issues: [],
            diff,
          }),
        );
      if (init.method === "POST") return Promise.resolve(ok({ revision: 5 }));
      throw new Error(`Unexpected request ${path}`);
    });
    vi.stubGlobal("fetch", fetch);
    mount(<RequestMigration request={request} />);
    await waitFor(() =>
      expect(
        screen.getByRole<HTMLButtonElement>("button", {
          name: "Preview migration",
        }).disabled,
      ).toBe(false),
    );
    const apply = screen.getByRole<HTMLButtonElement>("button", {
      name: "Apply verified migration",
    });
    expect(apply.disabled).toBe(true);
    fireEvent.change(screen.getByLabelText("Node mappings"), {
      target: { value: '{"old":2}' },
    });
    fireEvent.click(
      screen.getByRole<HTMLButtonElement>("button", {
        name: "Preview migration",
      }),
    );
    expect(await screen.findByRole("alert")).toBeTruthy();
    expect(fetch).toHaveBeenCalledTimes(1);
    fireEvent.change(screen.getByLabelText("Node mappings"), {
      target: { value: '{"old":"new"}' },
    });
    fireEvent.click(
      screen.getByRole<HTMLButtonElement>("button", {
        name: "Preview migration",
      }),
    );
    await waitFor(() => expect(apply.disabled).toBe(false));
    fireEvent.change(screen.getByLabelText("Node mappings"), {
      target: { value: "{}" },
    });
    expect(apply.disabled).toBe(true);
    fireEvent.change(screen.getByLabelText("Node mappings"), {
      target: { value: '{"old":"new"}' },
    });
    fireEvent.click(apply);
    expect(await screen.findByRole("status")).toHaveProperty(
      "textContent",
      "Request migrated successfully.",
    );
    const migrationCall = fetch.mock.calls.find(([url]) =>
      String(url).endsWith("/migration"),
    );
    expect(JSON.parse(migrationCall![1].body)).toEqual({
      targetSnapshotId: "v2",
      expectedRevision: 4,
      mapping: { old: "new" },
    });
  });
  it("displays incompatibility and API errors without enabling apply", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockImplementation((url) =>
        Promise.resolve(
          ok(
            String(url).endsWith("versions")
              ? snapshots
              : {
                  sourceSnapshotId: "v1",
                  targetSnapshotId: "v2",
                  expectedRevision: 4,
                  canMigrate: false,
                  issues: [
                    {
                      path: "review",
                      code: "missing",
                      message: "Target node missing",
                    },
                  ],
                  diff,
                },
          ),
        ),
      ),
    );
    mount(<RequestMigration request={request} />);
    await waitFor(() =>
      expect(
        screen.getByRole<HTMLButtonElement>("button", {
          name: "Preview migration",
        }).disabled,
      ).toBe(false),
    );
    fireEvent.click(
      screen.getByRole<HTMLButtonElement>("button", {
        name: "Preview migration",
      }),
    );
    expect(await screen.findByText("review: Target node missing")).toBeTruthy();
    expect(
      screen.getByRole<HTMLButtonElement>("button", {
        name: "Apply verified migration",
      }).disabled,
    ).toBe(true);
  });
  it("does not expose migration controls for terminal requests", () => {
    vi.stubGlobal("fetch", vi.fn().mockResolvedValue(ok(snapshots)));
    const { container } = mount(
      <RequestMigration request={{ ...request, status: "completed" }} />,
    );
    expect(container.textContent).toBe("");
  });
});

describe("human task workspace", () => {
  it("links a task to its request, assigns it and completes with current refreshed revision", async () => {
    let currentTask = task;
    const fetch = vi.fn().mockImplementation((url, init) => {
      if (init.method === "GET")
        return Promise.resolve(
          ok({ items: [currentTask], total: 1, page: 1, pageSize: 30 }),
        );
      if (String(url).endsWith("claim"))
        currentTask = { ...task, assignee: "reviewer", revision: 5 };
      return Promise.resolve(ok({}));
    });
    vi.stubGlobal("fetch", fetch);
    const inspect = vi.fn();
    mount(<TaskWorkspace workflowId="Approval" onOpenRequest={inspect} />);
    expect(await screen.findByText("Review order")).toBeTruthy();
    expect(screen.getByText("reviewers")).toBeTruthy();
    fireEvent.click(
      screen.getByRole<HTMLButtonElement>("button", {
        name: "Inspect request",
      }),
    );
    expect(inspect).toHaveBeenCalledWith("request-1");
    fireEvent.click(
      screen.getByRole<HTMLButtonElement>("button", { name: "Open task" }),
    );
    expect(screen.getByText("Form: order-form")).toBeTruthy();
    fireEvent.change(screen.getByLabelText("Assignee"), {
      target: { value: " reviewer " },
    });
    fireEvent.click(
      screen.getByRole<HTMLButtonElement>("button", { name: "Assign" }),
    );
    await screen.findByText(/reviewer · due/);
    fireEvent.change(screen.getByLabelText("Completion data"), {
      target: { value: '{"approved":false}' },
    });
    fireEvent.click(
      screen.getByRole<HTMLButtonElement>("button", { name: "Complete task" }),
    );
    await waitFor(() => expect(screen.queryByRole("dialog")).toBeNull());
    const claim = fetch.mock.calls.find(([url]) =>
      String(url).endsWith("claim"),
    );
    expect(JSON.parse(claim![1].body)).toEqual({
      expectedRevision: 4,
      assignee: "reviewer",
    });
    const complete = fetch.mock.calls.find(([url]) =>
      String(url).endsWith("complete"),
    );
    expect(JSON.parse(complete![1].body)).toEqual({
      expectedRevision: 5,
      output: { approved: false },
    });
  });
  it("validates completion data and preserves the open form on conflict", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockImplementation((_, init) =>
        Promise.resolve(
          init.method === "GET"
            ? ok({ items: [task], total: 1, page: 1, pageSize: 30 })
            : new Response(JSON.stringify({ error: "Already completed" }), {
                status: 409,
              }),
        ),
      ),
    );
    mount(<TaskWorkspace workflowId="Approval" onOpenRequest={vi.fn()} />);
    fireEvent.click(await screen.findByRole("button", { name: "Open task" }));
    fireEvent.change(screen.getByLabelText("Completion data"), {
      target: { value: "null" },
    });
    fireEvent.click(
      screen.getByRole<HTMLButtonElement>("button", { name: "Complete task" }),
    );
    expect(
      await screen.findByText("Request input must be a JSON object."),
    ).toBeTruthy();
    fireEvent.change(screen.getByLabelText("Completion data"), {
      target: { value: "{}" },
    });
    fireEvent.click(
      screen.getByRole<HTMLButtonElement>("button", { name: "Complete task" }),
    );
    expect(await screen.findByText("Already completed")).toBeTruthy();
    expect(screen.getByRole("dialog")).toBeTruthy();
  });
  it("paginates tasks and displays an empty second page", async () => {
    const fetch = vi.fn().mockImplementation((url) => {
      const page = Number(new URL(String(url)).searchParams.get("page"));
      return Promise.resolve(
        ok({ items: page === 1 ? [task] : [], total: 31, page, pageSize: 30 }),
      );
    });
    vi.stubGlobal("fetch", fetch);
    mount(<TaskWorkspace workflowId="Approval" onOpenRequest={vi.fn()} />);
    await screen.findByText("Review order");
    fireEvent.click(
      screen.getByRole<HTMLButtonElement>("button", { name: "Next" }),
    );
    await screen.findByText("No pending human tasks.");
    expect(screen.getByText("Page 2 · 31 tasks")).toBeTruthy();
    fireEvent.click(
      screen.getByRole<HTMLButtonElement>("button", { name: "Previous" }),
    );
    await screen.findByText("Review order");
  });
  it("shows task loading and query failures", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(JSON.stringify({ error: "Tasks unavailable" }), {
          status: 503,
        }),
      ),
    );
    mount(<TaskWorkspace workflowId="Approval" onOpenRequest={vi.fn()} />);
    expect(screen.getByText("Loading tasks…")).toBeTruthy();
    expect(await screen.findByText("Tasks unavailable")).toBeTruthy();
  });
});
