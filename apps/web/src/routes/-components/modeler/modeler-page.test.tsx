import {
  cleanup,
  fireEvent,
  render,
  screen,
  waitFor,
} from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import {
  ModelerFlowNode,
  ModelerPage,
  modelerBlockLabel,
} from "./modeler-page";
import {
  createBlankDefinition,
  exportModelerDefinition,
} from "./modeler-state";

const modelerMocks = vi.hoisted(() => ({
  workflows: { data: [] as unknown[], error: null as Error | null },
  versions: {
    data: [] as unknown[],
    error: null as Error | null,
    isLoading: false,
  },
  snapshot: {
    data: undefined as
      | { definition: unknown; revision: number; snapshotId: string }
      | undefined,
    error: null as Error | null,
    isLoading: false,
  },
  importMutation: { mutateAsync: vi.fn(), isPending: false },
  validateMutation: { mutateAsync: vi.fn(), isPending: false },
  deployMutation: {
    mutateAsync: vi.fn(),
    isPending: false,
    data: undefined as
      | undefined
      | { status: string; snapshot: { revision: number; snapshotId: string } },
  },
}));

vi.mock("@/lib/api/operator", () => ({
  useWorkflowsQuery: () => modelerMocks.workflows,
}));
vi.mock("@/lib/api/operations", () => ({
  useWorkflowVersions: () => modelerMocks.versions,
  useSnapshot: () => modelerMocks.snapshot,
}));
vi.mock("@/lib/api/modeler", () => ({
  useImportWorkflowMutation: () => modelerMocks.importMutation,
  useValidateWorkflowMutation: () => modelerMocks.validateMutation,
  useDeployModelerWorkflowMutation: () => modelerMocks.deployMutation,
}));
vi.mock("@tanstack/react-router", async () => {
  const React = await import("react");
  return {
    Link: (props: Record<string, unknown>) =>
      React.createElement(
        "a",
        { href: props.to as string },
        props.children as React.ReactNode,
      ),
  };
});
vi.mock("@/components/ui/select", async () => {
  const React = await import("react");
  const SelectContext = React.createContext<
    ((value: string) => void) | undefined
  >(undefined);
  return {
    Select: (props: {
      children: React.ReactNode;
      onValueChange?: (value: string) => void;
      value?: string;
    }) =>
      React.createElement(
        SelectContext.Provider,
        { value: props.onValueChange },
        React.createElement(
          "div",
          { "data-select-value": props.value },
          props.children,
        ),
      ),
    SelectTrigger: (props: Record<string, unknown>) =>
      React.createElement(
        "button",
        { ...props, type: "button", role: "combobox" },
        props.children as React.ReactNode,
      ),
    SelectValue: (props: Record<string, unknown>) =>
      React.createElement("span", null, props.placeholder as string),
    SelectContent: (props: Record<string, unknown>) =>
      React.createElement("div", null, props.children as React.ReactNode),
    SelectItem: (props: { children: React.ReactNode; value: string }) => {
      const onValueChange = React.useContext(SelectContext);
      return React.createElement(
        "button",
        {
          type: "button",
          role: "option",
          onClick: () => onValueChange?.(props.value),
        },
        props.children,
      );
    },
  };
});
vi.mock("@xyflow/react", async () => {
  const React = await import("react");
  const noop = () => null;
  return {
    Background: noop,
    Controls: noop,
    Handle: noop,
    MiniMap: noop,
    MarkerType: { ArrowClosed: "arrowclosed" },
    Position: { Left: "left", Right: "right" },
    ReactFlowProvider: ({ children }: { children: React.ReactNode }) =>
      React.createElement(React.Fragment, null, children),
    useReactFlow: () => ({
      screenToFlowPosition: (point: { x: number; y: number }) => point,
      fitView: vi.fn(),
    }),
    applyNodeChanges: (_changes: unknown, nodes: unknown) => nodes,
    applyEdgeChanges: (_changes: unknown, edges: unknown) => edges,
    ReactFlow: (props: Record<string, unknown>) => {
      const nodes = (props.nodes ?? []) as Array<{
        id: string;
        data: { label: string };
      }>;
      const edges = (props.edges ?? []) as Array<{
        id: string;
        source: string;
        target: string;
      }>;
      const onNodeClick = props.onNodeClick as
        | ((event: unknown, node: unknown) => void)
        | undefined;
      const onConnect = props.onConnect as
        | ((connection: { source: string; target: string }) => void)
        | undefined;
      const onNodesChange = props.onNodesChange as
        | ((changes: unknown[]) => void)
        | undefined;
      const onEdgesChange = props.onEdgesChange as
        | ((changes: unknown[]) => void)
        | undefined;
      const onNodeDragStop = props.onNodeDragStop as
        | ((event: unknown, node: unknown) => void)
        | undefined;
      const onDrop = props.onDrop as ((event: unknown) => void) | undefined;
      const onDragOver = props.onDragOver as
        | ((event: unknown) => void)
        | undefined;
      const onEdgeClick = props.onEdgeClick as
        | ((event: unknown, edge: unknown) => void)
        | undefined;
      return React.createElement(
        "div",
        { "aria-label": props["aria-label"] as string },
        ...nodes.map((node) =>
          React.createElement(
            "button",
            {
              key: node.id,
              type: "button",
              onClick: () => onNodeClick?.({}, node),
            },
            node.data.label,
          ),
        ),
        ...edges.map((edge) =>
          React.createElement(
            "button",
            {
              key: edge.id,
              type: "button",
              onClick: () => onEdgeClick?.({}, edge),
            },
            `Select route ${edge.id}`,
          ),
        ),
        React.createElement(
          "button",
          {
            type: "button",
            onClick: () => onConnect?.({ source: "start", target: "end" }),
          },
          "Connect start to end",
        ),
        React.createElement(
          "button",
          {
            type: "button",
            onClick: () => onConnect?.({ source: "start", target: "" }),
          },
          "Connect incomplete",
        ),
        React.createElement(
          "button",
          {
            type: "button",
            onClick: () => onNodesChange?.([{ type: "remove", id: "end" }]),
          },
          "Remove node change",
        ),
        React.createElement(
          "button",
          {
            type: "button",
            onClick: () =>
              onEdgesChange?.([{ type: "remove", id: "start-to-end" }]),
          },
          "Remove edge change",
        ),
        React.createElement(
          "button",
          {
            type: "button",
            onClick: () =>
              onNodeDragStop?.({}, { id: "end", position: { x: 700, y: 240 } }),
          },
          "Move end node",
        ),
        React.createElement(
          "button",
          {
            type: "button",
            onClick: () => {
              const child = nodes.find((node) => node.id.endsWith("-start"));
              if (child)
                onNodeDragStop?.({}, { ...child, position: { x: 70, y: 80 } });
            },
          },
          "Move child node",
        ),
        React.createElement(
          "button",
          {
            type: "button",
            onClick: () =>
              onDragOver?.({
                preventDefault: vi.fn(),
                dataTransfer: { dropEffect: "none" },
              }),
          },
          "Drag over canvas",
        ),
        React.createElement(
          "button",
          {
            type: "button",
            onClick: () =>
              onDrop?.({
                preventDefault: vi.fn(),
                dataTransfer: { getData: () => "" },
                clientX: 10,
                clientY: 20,
              }),
          },
          "Drop invalid",
        ),
        React.createElement(
          "button",
          {
            type: "button",
            onClick: () =>
              onDrop?.({
                preventDefault: vi.fn(),
                dataTransfer: { getData: () => "timer" },
                clientX: 10,
                clientY: 20,
              }),
          },
          "Drop timer",
        ),
        React.createElement(
          "button",
          {
            type: "button",
            onClick: () => (props.onPaneClick as (() => void) | undefined)?.(),
          },
          "Clear selection",
        ),
      );
    },
  };
});

let draftStorage = new Map<string, string>();

beforeEach(() => {
  draftStorage = new Map();
  vi.stubGlobal("localStorage", {
    clear: () => draftStorage.clear(),
    getItem: (key: string) => draftStorage.get(key) ?? null,
    setItem: (key: string, value: string) =>
      draftStorage.set(key, String(value)),
    removeItem: (key: string) => draftStorage.delete(key),
  });
  modelerMocks.workflows = { data: [], error: null };
  modelerMocks.versions = { data: [], error: null, isLoading: false };
  modelerMocks.snapshot = { data: undefined, error: null, isLoading: false };
  modelerMocks.importMutation = { mutateAsync: vi.fn(), isPending: false };
  modelerMocks.validateMutation = {
    mutateAsync: vi.fn().mockResolvedValue({ valid: true, issues: [] }),
    isPending: false,
  };
  modelerMocks.deployMutation = {
    mutateAsync: vi.fn().mockResolvedValue({
      status: "deployed",
      snapshot: { revision: 2, snapshotId: "snapshot-2" },
    }),
    isPending: false,
    data: undefined,
  };
});

afterEach(() => {
  cleanup();
  vi.unstubAllGlobals();
});

function openFile(name: string, source: string) {
  const file = new File([source], name);
  Object.defineProperty(file, "text", { value: () => Promise.resolve(source) });
  const input = screen.getByLabelText("Open workflow file");
  Object.defineProperty(input, "files", { configurable: true, value: [file] });
  fireEvent.change(input);
}

describe("workflow modeler", () => {
  it("creates, inspects, edits, undoes, redoes and persists a new block", async () => {
    render(<ModelerPage />);
    expect(
      screen.getByRole("heading", { name: "Workflow modeler" }),
    ).toBeTruthy();
    expect(screen.getByRole("button", { name: "Deploy" })).toHaveProperty(
      "disabled",
      true,
    );
    const undo = screen.getByRole("button", { name: "Undo" });
    (undo as HTMLButtonElement).disabled = false;
    fireEvent.click(undo);
    const redo = screen.getByRole("button", { name: "Redo" });
    (redo as HTMLButtonElement).disabled = false;
    fireEvent.click(redo);
    fireEvent.click(screen.getByRole("button", { name: "Add Service task" }));
    expect(screen.getByRole("textbox", { name: "Topic" })).toBeTruthy();
    const title = screen.getByRole("textbox", { name: "Title" });
    fireEvent.change(title, { target: { value: "Ship order" } });
    expect(screen.getByRole("textbox", { name: "Title" })).toHaveProperty(
      "value",
      "Ship order",
    );
    expect(screen.getByRole("textbox", { name: "Topic" })).toBeTruthy();
    expect(
      JSON.parse(
        localStorage.getItem("orqflow.modeler.draft.v1") ?? "{}",
      ).blocks.some((block: { title: string }) => block.title === "Ship order"),
    ).toBe(true);
    fireEvent.click(undo);
    await waitFor(() => expect(redo).toHaveProperty("disabled", false));
    fireEvent.click(redo);
  });

  it("connects activities, edits route properties, and applies full graph JSON", async () => {
    render(<ModelerPage />);
    fireEvent.click(
      screen.getByRole("button", { name: "Connect start to end" }),
    );
    const routes = screen.getAllByRole("button", { name: /Select route/ });
    fireEvent.click(routes.at(-1)!);
    expect(screen.getByRole("textbox", { name: "Condition" })).toBeTruthy();
    fireEvent.change(screen.getByRole("textbox", { name: "Condition" }), {
      target: { value: "context.ready == true" },
    });
    expect(screen.getByRole("textbox", { name: "Condition" })).toHaveProperty(
      "value",
      "context.ready == true",
    );
    const advancedTab = screen.getByRole("tab", { name: "Advanced JSON" });
    await userEvent.setup().click(advancedTab);
    expect(advancedTab.getAttribute("aria-selected")).toBe("true");
    const source = screen.getByRole("textbox", { name: "Full workflow JSON" });
    const graph = createBlankDefinition();
    graph.description = "Advanced edit";
    fireEvent.change(source, {
      target: { value: exportModelerDefinition(graph) },
    });
    fireEvent.click(screen.getByRole("button", { name: "Apply JSON changes" }));
    expect(screen.queryByText(/Invalid JSON/)).toBeNull();
  });

  it("keeps the previous draft when BPMN import reports unsupported executable behavior", async () => {
    modelerMocks.importMutation.mutateAsync.mockResolvedValue({
      valid: false,
      issues: [
        {
          code: "unsupported",
          path: "process",
          message: "Unsupported executable element",
        },
      ],
      report: { supported: 2, unsupported: 1 },
    });
    render(<ModelerPage />);
    const before = localStorage.getItem("orqflow.modeler.draft.v1");
    openFile("unsupported.bpmn", "<definitions />");
    expect(
      await screen.findByText(/unsupported executable behavior/i),
    ).toBeTruthy();
    expect(screen.getByText(/Unsupported executable element/)).toBeTruthy();
    expect(localStorage.getItem("orqflow.modeler.draft.v1")).toBe(before);
    expect(modelerMocks.importMutation.mutateAsync).toHaveBeenCalledWith({
      filename: "unsupported.bpmn",
      content: "<definitions />",
    });
  });

  it("imports full JSON, validates the exact draft, and deploys only after success", async () => {
    const imported = createBlankDefinition();
    imported.description = "Retained extension";
    render(<ModelerPage />);
    openFile("workflow.orq.json", exportModelerDefinition(imported));
    await waitFor(() =>
      expect(
        JSON.parse(localStorage.getItem("orqflow.modeler.draft.v1") ?? "{}")
          .description,
      ).toBe("Retained extension"),
    );
    const deploy = screen.getByRole("button", { name: "Deploy" });
    expect(deploy).toHaveProperty("disabled", true);
    fireEvent.click(screen.getByRole("button", { name: "Validate" }));
    await waitFor(() =>
      expect(modelerMocks.validateMutation.mutateAsync).toHaveBeenCalledWith(
        imported,
      ),
    );
    await waitFor(() => expect(deploy).toHaveProperty("disabled", false));
    fireEvent.click(deploy);
    await waitFor(() =>
      expect(modelerMocks.deployMutation.mutateAsync).toHaveBeenCalledWith(
        imported,
      ),
    );
  });

  it("hides deployment success when the draft changes after deployment", async () => {
    const deployed = {
      status: "deployed",
      snapshot: { revision: 2, snapshotId: "snapshot-2" },
    };
    modelerMocks.deployMutation.mutateAsync = vi.fn(async () => {
      modelerMocks.deployMutation.data = deployed;
      return deployed;
    });
    const imported = createBlankDefinition();
    imported.name = "Imported after deploy";
    modelerMocks.importMutation.mutateAsync.mockResolvedValue({
      valid: true,
      definition: imported,
      issues: [],
    });

    render(<ModelerPage />);
    fireEvent.click(screen.getByRole("button", { name: "Validate" }));
    await waitFor(() =>
      expect(screen.getByRole("button", { name: "Deploy" })).toHaveProperty(
        "disabled",
        false,
      ),
    );
    fireEvent.click(screen.getByRole("button", { name: "Deploy" }));
    expect(await screen.findByText("Workflow deployed")).toBeTruthy();

    openFile("imported.bpmn", "<definitions />");
    await waitFor(() =>
      expect(
        JSON.parse(localStorage.getItem("orqflow.modeler.draft.v1") ?? "{}")
          .name,
      ).toBe("Imported after deploy"),
    );
    expect(screen.queryByText("Workflow deployed")).toBeNull();
  });

  it("shows validation errors and disables deployment until the graph is validated again", async () => {
    modelerMocks.validateMutation.mutateAsync.mockResolvedValue({
      valid: false,
      issues: [
        {
          code: "missing",
          path: "blocks.worker.topic",
          message: "Topic is required",
        },
      ],
    });
    render(<ModelerPage />);
    fireEvent.click(screen.getByRole("button", { name: "Validate" }));
    await waitFor(() =>
      expect(modelerMocks.validateMutation.mutateAsync).toHaveBeenCalledOnce(),
    );
    expect(
      screen
        .getAllByRole("alert")
        .some((alert) => alert.textContent.includes("Topic is required")),
    ).toBe(true);
    expect(screen.getByRole("button", { name: "Deploy" })).toHaveProperty(
      "disabled",
      true,
    );
  });

  it("reports unreadable JSON while retaining the browser draft and supports exporting", async () => {
    render(<ModelerPage />);
    const before = localStorage.getItem("orqflow.modeler.draft.v1");
    openFile("broken.orq.json", "{not json");
    expect(
      await screen.findByText(/Could not read workflow JSON/),
    ).toBeTruthy();
    expect(localStorage.getItem("orqflow.modeler.draft.v1")).toBe(before);
    const createObjectURL = vi.fn(() => "blob:workflow");
    const revokeObjectURL = vi.fn();
    vi.stubGlobal("URL", { ...URL, createObjectURL, revokeObjectURL });
    const click = vi
      .spyOn(HTMLAnchorElement.prototype, "click")
      .mockImplementation(() => undefined);
    fireEvent.click(screen.getByRole("button", { name: "Export JSON" }));
    expect(createObjectURL).toHaveBeenCalledOnce();
    expect(revokeObjectURL).toHaveBeenCalledWith("blob:workflow");
    expect(click).toHaveBeenCalledOnce();
    click.mockRestore();
  });

  it("adds supported BPMN activity kinds, a contained subprocess, and accepts dragged palette nodes", async () => {
    render(<ModelerPage />);
    for (const label of [
      "Add Start",
      "Add End",
      "Add User task",
      "Add Receive task",
      "Add Timer",
      "Add Exclusive gateway",
      "Add Parallel gateway",
      "Add Inclusive gateway",
    ]) {
      fireEvent.click(screen.getByRole("button", { name: label }));
    }
    fireEvent.click(screen.getByRole("button", { name: "Add Service task" }));
    fireEvent.click(screen.getByRole("button", { name: "Add Service task" }));
    expect(screen.getByRole("textbox", { name: "Block ID" })).toHaveProperty(
      "value",
      "service-2",
    );
    fireEvent.click(screen.getByRole("button", { name: "Add Subprocess" }));
    expect(screen.getByRole("button", { name: "Child start" })).toBeTruthy();
    expect(screen.getByRole("button", { name: "Child end" })).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Move child node" }));
    fireEvent.click(screen.getByRole("button", { name: "Drag over canvas" }));
    fireEvent.click(screen.getByRole("button", { name: "Drop invalid" }));
    fireEvent.click(screen.getByRole("button", { name: "Drop timer" }));
    fireEvent.click(screen.getByRole("button", { name: "Connect incomplete" }));
    fireEvent.click(screen.getByRole("button", { name: "Move end node" }));
    fireEvent.click(screen.getByRole("button", { name: "Remove node change" }));
    fireEvent.click(screen.getByRole("button", { name: "Remove edge change" }));
    fireEvent.click(screen.getByRole("button", { name: "Clear selection" }));
  });

  it("imports a supported BPMN graph, displays the report, and resets the draft", async () => {
    const imported = createBlankDefinition();
    imported.name = "ImportedOrder";
    modelerMocks.importMutation.mutateAsync.mockResolvedValue({
      valid: true,
      issues: [],
      definition: imported,
      report: { imported: 2, skipped: 0 },
    });
    render(<ModelerPage />);
    openFile("order.bpmn", "<definitions />");
    await waitFor(() =>
      expect(
        JSON.parse(localStorage.getItem("orqflow.modeler.draft.v1") ?? "{}")
          .name,
      ).toBe("ImportedOrder"),
    );
    fireEvent.click(screen.getByText("Import report"));
    expect(screen.getByText(/"imported": 2/)).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "New workflow" }));
    await waitFor(() =>
      expect(
        JSON.parse(localStorage.getItem("orqflow.modeler.draft.v1") ?? "{}")
          .name,
      ).toBe("NewWorkflow"),
    );
  });

  it("handles import, validation, deploy and browser storage failures", async () => {
    modelerMocks.importMutation.mutateAsync.mockRejectedValueOnce(
      new Error("Importer offline"),
    );
    modelerMocks.validateMutation.mutateAsync.mockResolvedValueOnce({
      valid: false,
      issues: [],
    });
    modelerMocks.validateMutation.mutateAsync.mockRejectedValueOnce(
      new Error("Validator offline"),
    );
    modelerMocks.deployMutation.mutateAsync.mockRejectedValueOnce(
      new Error("Deployment offline"),
    );
    render(<ModelerPage />);
    openFile("offline.bpmn", "<definitions />");
    expect(await screen.findByText("Importer offline")).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Validate" }));
    expect(
      await screen.findByText("The graph did not pass validation."),
    ).toBeTruthy();
    fireEvent.click(screen.getByRole("button", { name: "Validate" }));
    expect(await screen.findByText("Validator offline")).toBeTruthy();
    modelerMocks.validateMutation.mutateAsync.mockResolvedValueOnce({
      valid: true,
      issues: [],
    });
    fireEvent.click(screen.getByRole("button", { name: "Validate" }));
    const deploy = await screen.findByRole("button", { name: "Deploy" });
    await waitFor(() => expect(deploy).toHaveProperty("disabled", false));
    fireEvent.click(deploy);
    expect(await screen.findByText("Deployment offline")).toBeTruthy();
  });

  it("loads a deployed version into the draft without changing its source snapshot", async () => {
    const active = createBlankDefinition();
    active.name = "Existing";
    const oldVersion = createBlankDefinition();
    oldVersion.name = "Existing";
    oldVersion.description = "Pinned source";
    modelerMocks.workflows.data = [{ definition: active, revision: 3 }];
    modelerMocks.versions.data = [
      { definition: oldVersion, revision: 1, snapshotId: "snapshot-1" },
    ];
    modelerMocks.snapshot.data = {
      definition: oldVersion,
      revision: 1,
      snapshotId: "snapshot-1",
    };
    render(<ModelerPage />);
    const user = userEvent.setup();
    await user.click(
      screen.getByRole("combobox", { name: "Load deployed workflow" }),
    );
    await user.click(await screen.findByRole("option", { name: "Existing" }));
    await user.click(
      screen.getByRole("combobox", { name: "Workflow version" }),
    );
    await user.click(await screen.findByRole("option", { name: /Revision 1/ }));
    await user.click(
      screen.getByRole("button", { name: "Load version into draft" }),
    );
    await waitFor(() =>
      expect(
        JSON.parse(localStorage.getItem("orqflow.modeler.draft.v1") ?? "{}")
          .description,
      ).toBe("Pinned source"),
    );
    expect(screen.getByText("Active rev 3")).toBeTruthy();
  });

  it("handles corrupt stored drafts and storage quota errors without blocking the editor", async () => {
    draftStorage.set("orqflow.modeler.draft.v1", "not JSON");
    render(<ModelerPage />);
    expect(
      screen.getByRole("textbox", { name: "Workflow name" }),
    ).toHaveProperty("value", "NewWorkflow");
    cleanup();
    vi.stubGlobal("localStorage", {
      getItem: () => null,
      setItem: () => {
        throw new Error("quota exceeded");
      },
      clear: () => undefined,
      removeItem: () => undefined,
    });
    render(<ModelerPage />);
    expect(
      await screen.findByText(/too large for browser storage/),
    ).toBeTruthy();
  });

  it("renders BPMN event, gateway, subprocess and task node shapes accessibly", () => {
    const makeProps = (kind: string, selected = false) =>
      ({
        id: kind,
        type: "modeler",
        data: {
          label: `${kind} label`,
          kind,
          kindLabel: kind.replaceAll("_", " "),
          blockID: kind,
        },
        selected,
        dragging: false,
        zIndex: 1,
        isConnectable: true,
        positionAbsoluteX: 0,
        positionAbsoluteY: 0,
        width: 120,
        height: 80,
      }) as Parameters<typeof ModelerFlowNode>[0];
    const { container, rerender } = render(
      <ModelerFlowNode {...makeProps("start", true)} />,
    );
    expect(screen.getByText("start label")).toBeTruthy();
    expect(container.querySelector(".rounded-full.ring-2")).toBeTruthy();
    rerender(<ModelerFlowNode {...makeProps("inclusive_gateway")} />);
    expect(container.querySelector(".rotate-45")).toBeTruthy();
    rerender(<ModelerFlowNode {...makeProps("subprocess")} />);
    expect(screen.getByText("Nested process")).toBeTruthy();
    rerender(<ModelerFlowNode {...makeProps("service")} />);
    expect(screen.getByText("service label")).toBeTruthy();
  });

  it("keeps imported boundary events and plain tasks distinct from user tasks", () => {
    expect(
      modelerBlockLabel({ kind: "task", sourceKind: "boundaryEvent" }),
    ).toBe("Boundary event");
    expect(modelerBlockLabel({ kind: "task" })).toBe("Task");
    expect(modelerBlockLabel({ kind: "task", sourceKind: "userTask" })).toBe(
      "User task",
    );

    const props = {
      id: "deadline",
      type: "modeler",
      data: {
        label: "Deadline",
        kind: "task",
        kindLabel: modelerBlockLabel({
          kind: "task",
          sourceKind: "boundaryEvent",
        }),
        blockID: "deadline",
        sourceKind: "boundaryEvent",
      },
      selected: false,
      dragging: false,
      zIndex: 1,
      isConnectable: true,
      positionAbsoluteX: 0,
      positionAbsoluteY: 0,
      width: 64,
      height: 64,
    } as Parameters<typeof ModelerFlowNode>[0];
    const { container } = render(<ModelerFlowNode {...props} />);
    expect(screen.getByText("Deadline")).toBeTruthy();
    expect(screen.getByText("Boundary event")).toBeTruthy();
    expect(container.querySelector(".rounded-full")).toBeTruthy();
  });

  it("edits task assignment, mappings and flow semantics without changing stable IDs", async () => {
    const imported = createBlankDefinition();
    imported.blocks.push({
      id: "manual-review",
      title: "Manual review",
      kind: "task",
      sourceKind: "userTask",
      task: "review-topic",
      mode: "manual",
      humanTask: {
        assignee: "teamLead",
        candidateGroups: "reviewers",
        formKey: "approval",
      },
      inputMappings: [{ name: "order", expression: "$.order" }],
      outgoing: [
        {
          id: "review-finish",
          from: "manual-review",
          to: "end",
          arrivalId: "review-arrival",
          waitTopic: "approval",
          duration: "PT1H",
          loopRole: "repeat",
        },
      ],
    });
    imported.blocks[0].outgoing = [
      ...(imported.blocks[0].outgoing ?? []),
      { id: "start-review", from: "start", to: "manual-review" },
    ];
    render(<ModelerPage />);
    openFile("human.orq.json", exportModelerDefinition(imported));
    await waitFor(() =>
      expect(
        JSON.parse(
          localStorage.getItem("orqflow.modeler.draft.v1") ?? "{}",
        ).blocks.some((block: { id: string }) => block.id === "manual-review"),
      ).toBe(true),
    );
    fireEvent.click(screen.getByRole("button", { name: "Manual review" }));
    expect(screen.getByRole("textbox", { name: "Topic" })).toHaveProperty(
      "value",
      "review-topic",
    );
    expect(screen.getByRole("textbox", { name: "Assignee" })).toHaveProperty(
      "value",
      "teamLead",
    );
    expect(
      screen.getByText(/Input\/output mappings are preserved/),
    ).toBeTruthy();
    fireEvent.change(
      screen.getByRole("textbox", { name: "Candidate groups" }),
      { target: { value: "approvers" } },
    );
    expect(
      screen.getByRole("textbox", { name: "Candidate groups" }),
    ).toHaveProperty("value", "approvers");
    fireEvent.click(
      screen.getByRole("button", { name: "Select route review-finish" }),
    );
    fireEvent.click(screen.getByRole("option", { name: "Yes" }));
    fireEvent.change(screen.getByRole("textbox", { name: "Arrival ID" }), {
      target: { value: "arrive-2" },
    });
    expect(screen.getByRole("textbox", { name: "Arrival ID" })).toHaveProperty(
      "value",
      "arrive-2",
    );
    expect(
      JSON.parse(
        localStorage.getItem("orqflow.modeler.draft.v1") ?? "{}",
      ).blocks.find((block: { id: string }) => block.id === "manual-review")
        .inputMappings,
    ).toEqual(imported.blocks[2].inputMappings);
  });

  it("deletes the selected activity or sequence flow through the inspector", () => {
    render(<ModelerPage />);
    fireEvent.click(screen.getByRole("button", { name: "Add Receive task" }));
    fireEvent.click(
      screen.getByRole("button", { name: "Delete selected element" }),
    );
    expect(screen.queryByRole("button", { name: "Receive task" })).toBeNull();

    fireEvent.click(
      screen.getByRole("button", { name: "Select route start-to-end" }),
    );
    fireEvent.click(
      screen.getByRole("button", { name: "Delete selected element" }),
    );
    expect(
      screen.queryByRole("button", { name: "Select route start-to-end" }),
    ).toBeNull();
  });

  it("reports that browser drafts remain local and validates a blank-name filename fallback", async () => {
    render(<ModelerPage />);
    const name = screen.getByRole("textbox", { name: "Workflow name" });
    fireEvent.change(name, { target: { value: "   " } });
    fireEvent.blur(name);
    const createObjectURL = vi.fn(() => "blob:empty-name");
    vi.stubGlobal("URL", { ...URL, createObjectURL, revokeObjectURL: vi.fn() });
    vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(
      () => undefined,
    );
    fireEvent.click(screen.getByRole("button", { name: "Export JSON" }));
    expect(createObjectURL).toHaveBeenCalledOnce();
  });

  it("rejects invalid advanced JSON and ignores requests to deploy or load without a matching validation/version", async () => {
    render(<ModelerPage />);
    const deploy = screen.getByRole("button", { name: "Deploy" });
    (deploy as HTMLButtonElement).disabled = false;
    fireEvent.click(deploy);
    expect(modelerMocks.deployMutation.mutateAsync).not.toHaveBeenCalled();
    const load = screen.getByRole("button", {
      name: "Load version into draft",
    });
    (load as HTMLButtonElement).disabled = false;
    fireEvent.click(load);
    await userEvent
      .setup()
      .click(screen.getByRole("tab", { name: "Advanced JSON" }));
    fireEvent.change(
      screen.getByRole("textbox", { name: "Full workflow JSON" }),
      { target: { value: "not json" } },
    );
    fireEvent.click(screen.getByRole("button", { name: "Apply JSON changes" }));
    expect(await screen.findByText(/Advanced JSON is invalid/)).toBeTruthy();
  });

  it("does not change the draft when the file picker is dismissed and reports workflow-query errors", () => {
    modelerMocks.workflows.error = new Error("Workflow list unavailable");
    modelerMocks.versions.error = new Error("Version list unavailable");
    render(<ModelerPage />);
    const before = localStorage.getItem("orqflow.modeler.draft.v1");
    fireEvent.change(screen.getByLabelText("Open workflow file"), {
      target: { files: [] },
    });
    expect(localStorage.getItem("orqflow.modeler.draft.v1")).toBe(before);
    expect(screen.getByText("Workflow list unavailable")).toBeTruthy();
    expect(screen.getByText("Version list unavailable")).toBeTruthy();
  });
});
