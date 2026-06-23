import type * as React from "react";
import type { Root } from "react-dom/client";

import { act } from "react";
import { createRoot } from "react-dom/client";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { OpenWorkflowContentPayload } from "@/lib/api/modeler";

import type { OrqDocument, OrqImportState } from "./types";

import { ModelerPage } from "./modeler-page";

type QueryResult<T> = {
  data: T;
  isLoading: boolean;
  isFetching: boolean;
  refetch: ReturnType<typeof vi.fn>;
};

type MutationOptions<TData, TVariables> = {
  onSuccess?: (
    data: TData,
    variables: TVariables,
    onMutateResult?: unknown,
    context?: unknown,
  ) => void;
  onError?: (error: Error) => void;
};

type ModelerStateResponse = {
  workflowPath: string;
  sourceHash: string;
  sourceUpdatedAt: string;
  valid: boolean;
  definition: {
    name: string;
    blocks: Array<{
      id: string;
      title: string;
      kind: string;
      outgoing?: Array<{ id: string; from: string; to: string }>;
    }>;
  };
  document?: OrqDocument;
  imports?: OrqImportState[];
  sourceContent?: string;
  browserManaged?: boolean;
};

type MockApiState = {
  home: {
    activeWorkflowPath?: string;
    recent: Array<{
      path: string;
      name: string;
      directory: string;
      openedAt: string;
      exists: boolean;
    }>;
  };
  workflow: ModelerStateResponse;
  document: ModelerStateResponse;
  openedPaths: string[];
  openedContents: OpenWorkflowContentPayload[];
  savedLayouts: Array<{
    flow?: string;
    sourceHash: string;
    blocks: Array<{ blockId: string; x: number; y: number }>;
  }>;
  savedDocuments: Array<{ sourceHash: string; document: OrqDocument }>;
};

declare global {
  var IS_REACT_ACT_ENVIRONMENT: boolean | undefined;
}

const mockApiState: MockApiState = {
  home: {
    activeWorkflowPath: "/workspace/orders.orq",
    recent: [],
  },
  workflow: buildWorkflowState(),
  document: buildDocumentState(),
  openedPaths: [],
  openedContents: [],
  savedLayouts: [],
  savedDocuments: [],
};

vi.mock("./flow-canvas", () => {
  function MockFlowCanvas({
    onMoveBlock,
    onDropBlock,
  }: {
    onMoveBlock?: (blockId: string, position: { x: number; y: number }) => void;
    onDropBlock?: (kind: "task", position: { x: number; y: number }) => void;
  }) {
    return (
      <div data-testid="flow-canvas">
        flow canvas
        <button
          type="button"
          onClick={() => onMoveBlock?.("start", { x: 320, y: 128 })}
        >
          Move start
        </button>
        <button
          type="button"
          onClick={() => onDropBlock?.("task", { x: 512, y: 384 })}
        >
          Drop task
        </button>
      </div>
    );
  }

  return {
    FlowCanvas: MockFlowCanvas,
    ModelerFlowCanvas: MockFlowCanvas,
  };
});

vi.mock("@/components/theme-toggle", () => ({
  ThemeToggle: () => <div>theme toggle</div>,
}));

vi.mock("@/components/ui/button", () => ({
  Button: ({
    children,
    type = "button",
    ...props
  }: React.ButtonHTMLAttributes<HTMLButtonElement>) => (
    <button type={type} {...props}>
      {children}
    </button>
  ),
}));

vi.mock("@/components/ui/input", () => ({
  Input: ({
    onChange,
    ...props
  }: React.InputHTMLAttributes<HTMLInputElement>) => (
    <input
      {...props}
      onChange={onChange}
      onInput={(event) =>
        onChange?.(event as unknown as React.ChangeEvent<HTMLInputElement>)
      }
    />
  ),
}));

vi.mock("@/components/ui/textarea", () => ({
  Textarea: (props: React.TextareaHTMLAttributes<HTMLTextAreaElement>) => (
    <textarea {...props} />
  ),
}));

vi.mock("@/components/ui/card", () => ({
  Card: ({ children, ...props }: React.HTMLAttributes<HTMLDivElement>) => (
    <div {...props}>{children}</div>
  ),
  CardAction: ({
    children,
    ...props
  }: React.HTMLAttributes<HTMLDivElement>) => <div {...props}>{children}</div>,
  CardContent: ({
    children,
    ...props
  }: React.HTMLAttributes<HTMLDivElement>) => <div {...props}>{children}</div>,
  CardDescription: ({
    children,
    ...props
  }: React.HTMLAttributes<HTMLDivElement>) => <div {...props}>{children}</div>,
  CardHeader: ({
    children,
    ...props
  }: React.HTMLAttributes<HTMLDivElement>) => <div {...props}>{children}</div>,
  CardTitle: ({ children, ...props }: React.HTMLAttributes<HTMLDivElement>) => (
    <div {...props}>{children}</div>
  ),
}));

vi.mock("@/components/ui/badge", () => ({
  Badge: ({ children, ...props }: React.HTMLAttributes<HTMLSpanElement>) => (
    <span {...props}>{children}</span>
  ),
}));

vi.mock("@/components/ui/scroll-area", () => ({
  ScrollArea: ({
    children,
    ...props
  }: React.HTMLAttributes<HTMLDivElement>) => <div {...props}>{children}</div>,
}));

vi.mock("@/components/ui/separator", () => ({
  Separator: (props: React.HTMLAttributes<HTMLHRElement>) => <hr {...props} />,
}));

vi.mock("@/components/ui/alert", () => ({
  Alert: ({ children, ...props }: React.HTMLAttributes<HTMLDivElement>) => (
    <div {...props}>{children}</div>
  ),
  AlertTitle: ({
    children,
    ...props
  }: React.HTMLAttributes<HTMLDivElement>) => <div {...props}>{children}</div>,
  AlertDescription: ({
    children,
    ...props
  }: React.HTMLAttributes<HTMLDivElement>) => <div {...props}>{children}</div>,
}));

vi.mock("@/components/ui/tabs", async () => {
  const React = await import("react");
  const TabsContext = React.createContext<{
    value: string;
    onValueChange: (value: string) => void;
  }>({ value: "", onValueChange: () => {} });

  return {
    Tabs: ({
      value,
      onValueChange,
      children,
    }: {
      value: string;
      onValueChange: (value: string) => void;
      children: React.ReactNode;
    }) => (
      <TabsContext.Provider value={{ value, onValueChange }}>
        <div>{children}</div>
      </TabsContext.Provider>
    ),
    TabsList: ({ children }: { children: React.ReactNode }) => (
      <div>{children}</div>
    ),
    TabsTrigger: ({
      value,
      children,
    }: {
      value: string;
      children: React.ReactNode;
    }) => {
      const context = React.useContext(TabsContext);
      return (
        <button
          type="button"
          data-state={context.value === value ? "active" : "inactive"}
          onClick={() => context.onValueChange(value)}
        >
          {children}
        </button>
      );
    },
  };
});

vi.mock("@/lib/api/modeler", () => ({
  useModelerHomeQuery: () => ({
    data: mockApiState.home,
    isLoading: false,
  }),
  useModelerWorkflowQuery: (
    enabled = true,
  ): QueryResult<ModelerStateResponse> =>
    ({
      data: enabled ? mockApiState.workflow : undefined,
      isLoading: false,
      isFetching: false,
      refetch: vi.fn(async () => ({ data: mockApiState.workflow })),
    }) as QueryResult<ModelerStateResponse>,
  useModelerDocumentQuery: (
    enabled = true,
  ): QueryResult<ModelerStateResponse> =>
    ({
      data: enabled ? mockApiState.document : undefined,
      isLoading: false,
      isFetching: false,
      refetch: vi.fn(async () => ({ data: mockApiState.document })),
    }) as QueryResult<ModelerStateResponse>,
  useOpenModelerWorkflowMutation: (
    options?: MutationOptions<ModelerStateResponse, string>,
  ) => ({
    isPending: false,
    mutate: (path: string) => {
      mockApiState.openedPaths.push(path);
      options?.onSuccess?.(mockApiState.workflow, path);
    },
  }),
  useOpenModelerWorkflowContentMutation: (
    options?: MutationOptions<ModelerStateResponse, OpenWorkflowContentPayload>,
  ) => ({
    isPending: false,
    mutate: (payload: OpenWorkflowContentPayload) => {
      mockApiState.openedContents.push(payload);
      options?.onSuccess?.(mockApiState.workflow, payload);
    },
  }),
  useSaveModelerLayoutMutation: (
    options?: MutationOptions<
      ModelerStateResponse,
      {
        flow?: string;
        sourceHash: string;
        blocks: Array<{ blockId: string; x: number; y: number }>;
      }
    >,
  ) => ({
    isPending: false,
    mutate: (payload: {
      flow?: string;
      sourceHash: string;
      blocks: Array<{ blockId: string; x: number; y: number }>;
    }) => {
      mockApiState.savedLayouts.push(payload);
      mockApiState.document = {
        ...mockApiState.document,
        sourceHash: "hash_layout",
      };
      options?.onSuccess?.(mockApiState.document, payload);
    },
  }),
  useSaveModelerDocumentMutation: (
    options?: MutationOptions<
      ModelerStateResponse,
      { sourceHash: string; document: OrqDocument }
    >,
  ) => ({
    isPending: false,
    mutate: (payload: { sourceHash: string; document: OrqDocument }) => {
      mockApiState.savedDocuments.push(payload);
      mockApiState.document = {
        ...mockApiState.document,
        sourceHash: "hash_b",
        document: structuredClone(payload.document),
        imports: buildImportStates(payload.document.imports ?? []),
      };
      options?.onSuccess?.(mockApiState.document, payload);
    },
  }),
}));

describe("ModelerPage document workbench", () => {
  let container: HTMLDivElement;
  let root: Root;

  beforeEach(async () => {
    globalThis.IS_REACT_ACT_ENVIRONMENT = true;
    resetMockApiState();
    container = document.createElement("div");
    document.body.appendChild(container);
    root = createRoot(container);
    await act(async () => {
      root.render(<ModelerPage />);
    });
  });

  afterEach(async () => {
    await act(async () => {
      root.unmount();
    });
    container.remove();
    document.body.innerHTML = "";
  });

  it("shows local and remote import states and opens the editable local import", async () => {
    await openRecentWorkflow(container);
    await clickButton(container, "Imports");

    expect(container.textContent).toContain("local");
    expect(container.textContent).toContain("remote");
    expect(container.textContent).toContain("payments");
    expect(container.textContent).toContain("SharedType");

    const openImportedFile = findButton(container, "Open imported file");
    expect(openImportedFile.disabled).toBe(false);

    await clickButton(container, "Open imported file");
    expect(mockApiState.openedPaths).toContain("/workspace/shared.orq");
  });

  it("saves edited import alias and path through the contract payload", async () => {
    await openRecentWorkflow(container);
    await clickButton(container, "Imports");

    expect(findSaveButton(container).disabled).toBe(true);
    expect(container.textContent).not.toContain("Save contract");
    expect(container.textContent).not.toContain("Save layout");

    const aliasInput = findInputByValue(container, "shared");
    const pathInput = findInputByValue(container, "./shared.orq");
    await setInputValue(aliasInput, "shared_lib");
    await setInputValue(pathInput, "./imports/shared-v2.orq");

    expect(container.textContent).toContain("Unsaved contract");
    expect(findSaveButton(container).disabled).toBe(false);
    expect(findSaveButton(container).textContent).toContain("Save contract");

    await clickButton(findSaveButton(container));

    expect(mockApiState.savedDocuments).toHaveLength(1);
    expect(mockApiState.savedDocuments[0].sourceHash).toBe("hash_a");
    expect(mockApiState.savedDocuments[0].document.imports?.[0]).toMatchObject({
      alias: "shared_lib",
      path: "./imports/shared-v2.orq",
    });
    expect(container.textContent).toContain("Workflow synced");
    expect(findSaveButton(container).disabled).toBe(true);
  });

  it("uses the single save button for layout-only edits", async () => {
    await openRecentWorkflow(container);

    await clickButton(container, "Move start");

    expect(container.textContent).toContain("Unsaved layout");
    expect(findSaveButton(container).disabled).toBe(false);
    expect(findSaveButton(container).textContent).toContain("Save layout");

    await clickButton(findSaveButton(container));

    expect(mockApiState.savedDocuments).toHaveLength(0);
    expect(mockApiState.savedLayouts).toHaveLength(1);
    expect(mockApiState.savedLayouts[0]).toMatchObject({
      flow: "orders",
      sourceHash: "hash_a",
    });
    expect(mockApiState.savedLayouts[0].blocks).toContainEqual({
      blockId: "start",
      x: 320,
      y: 128,
    });
    expect(container.textContent).toContain("Workflow synced");
  });

  it("creates dropped blocks as contract edits so save persists them", async () => {
    await openRecentWorkflow(container);

    await clickButton(container, "Drop task");

    expect(container.textContent).toContain("Task 1");
    expect(container.textContent).toContain("Unsaved contract");

    await clickButton(findSaveButton(container));

    expect(mockApiState.savedLayouts).toHaveLength(0);
    expect(mockApiState.savedDocuments).toHaveLength(1);
    expect(
      mockApiState.savedDocuments[0].document.flows?.[0]?.steps,
    ).toContainEqual(
      expect.objectContaining({
        name: "task_1",
        kind: "task",
      }),
    );
    expect(
      mockApiState.savedDocuments[0].document.layouts?.[0]?.blocks,
    ).toContainEqual({
      blockId: "task-1",
      x: 512,
      y: 384,
    });
  });

  it("tracks contract summary edits through save and resets the dirty badge", async () => {
    await openRecentWorkflow(container);
    await clickButton(container, "Contract");

    const syntaxInput = findInputByValue(container, "orq/v1");
    const packageInput = findInputByValue(container, "orders");
    await setInputValue(syntaxInput, "orq/v1");
    await setInputValue(packageInput, "orders.visual");

    expect(container.textContent).toContain("Unsaved contract");

    await clickButton(container, "Save contract");

    expect(mockApiState.savedDocuments.at(-1)?.document).toMatchObject({
      syntax: "orq/v1",
      package: "orders.visual",
    });
    expect(container.textContent).toContain("Workflow synced");
  });

  it("allows layout-only saves when workflow is invalid", async () => {
    mockApiState.document.valid = false;
    await openRecentWorkflow(container);

    await clickButton(container, "Move start");
    expect(findSaveButton(container).textContent).toContain("Save layout");
    expect(findSaveButton(container).disabled).toBe(false);

    await clickButton(findSaveButton(container));

    expect(mockApiState.savedDocuments).toHaveLength(0);
    expect(mockApiState.savedLayouts).toHaveLength(1);
    expect(mockApiState.savedLayouts[0].flow).toBe("orders");
  });

  it("keeps contract saves blocked until workflow is valid", async () => {
    mockApiState.document.valid = false;
    await openRecentWorkflow(container);
    await clickButton(container, "Imports");

    const aliasInput = findInputByValue(container, "shared");
    const pathInput = findInputByValue(container, "./shared.orq");
    await setInputValue(aliasInput, "shared_lib");
    await setInputValue(pathInput, "./imports/shared-v2.orq");

    expect(findSaveButton(container).textContent).toContain("Save contract");
    expect(findSaveButton(container).disabled).toBe(true);
    expect(container.textContent).toContain(
      "Fix validation issues before saving contract updates.",
    );
  });
});

function buildWorkflowState(): ModelerStateResponse {
  return {
    workflowPath: "/workspace/orders.orq",
    sourceHash: "hash_a",
    sourceUpdatedAt: "2026-05-17T10:00:00Z",
    valid: true,
    definition: {
      name: "orders",
      blocks: [
        {
          id: "start",
          title: "Start",
          kind: "start",
          outgoing: [{ id: "start->finish", from: "start", to: "finish" }],
        },
        { id: "finish", title: "Finish", kind: "finish" },
      ],
    },
  };
}

function buildDocumentState(): ModelerStateResponse {
  const imports = [
    { path: "./shared.orq", alias: "shared" },
    { path: "github.com/acme/payments.orq", alias: "payments" },
  ];
  return {
    ...buildWorkflowState(),
    document: {
      syntax: "orq/v1",
      package: "orders",
      imports,
      structs: [{ kind: "type", name: "OrderPayload" }],
      flows: [{ name: "orders", receiver: "ReceiveOrders" }],
    },
    imports: buildImportStates(imports),
  };
}

function buildImportStates(
  imports: Array<{ path: string; alias: string }>,
): OrqImportState[] {
  return imports.map((item) =>
    item.path.startsWith("./")
      ? {
          path: item.path,
          alias: item.alias,
          kind: "local",
          editable: true,
          resolvedPath: `/workspace/${item.path.replace(/^\.\//, "")}`,
          exportedDeclarations: [{ name: "SharedType", kind: "type" }],
        }
      : {
          path: item.path,
          alias: item.alias,
          kind: "remote",
          editable: false,
          exportedDeclarations: [{ name: "PaymentCube", kind: "cube" }],
        },
  );
}

function resetMockApiState() {
  mockApiState.home = {
    activeWorkflowPath: "/workspace/orders.orq",
    recent: [
      {
        path: "/workspace/orders.orq",
        name: "orders.orq",
        directory: "/workspace",
        openedAt: "2026-05-17T10:00:00Z",
        exists: true,
      },
    ],
  };
  mockApiState.workflow = buildWorkflowState();
  mockApiState.document = buildDocumentState();
  mockApiState.openedPaths = [];
  mockApiState.openedContents = [];
  mockApiState.savedLayouts = [];
  mockApiState.savedDocuments = [];
}

async function openRecentWorkflow(container: HTMLElement) {
  const openButtons = Array.from(
    container.querySelectorAll<HTMLButtonElement>("button"),
  ).filter((element) => element.textContent.trim() === "Open");
  const recentOpen = openButtons.at(-1);
  if (!recentOpen) {
    throw new Error("recent workflow open button not found");
  }
  await act(async () => {
    recentOpen.click();
  });
}

async function clickButton(target: HTMLElement, label?: string) {
  const button =
    target instanceof HTMLButtonElement
      ? target
      : findButton(target, label ?? "");
  await press(button);
}

function findButton(container: HTMLElement, label: string) {
  const button = Array.from(
    container.querySelectorAll<HTMLButtonElement>("button"),
  ).find((element) => element.textContent.trim() === label);
  if (!button) {
    throw new Error(`button ${label} not found`);
  }
  return button;
}

function findSaveButton(container: HTMLElement) {
  const button = Array.from(
    container.querySelectorAll<HTMLButtonElement>("button"),
  ).find((element) => element.textContent.trim().startsWith("Save"));
  if (!button) {
    throw new Error("save button not found");
  }
  return button;
}

async function setInputValue(input: HTMLInputElement, value: string) {
  await act(async () => {
    input.focus();
    const setter = Object.getOwnPropertyDescriptor(
      window.HTMLInputElement.prototype,
      "value",
    )?.set;
    if (!setter) {
      throw new Error("input value setter not found");
    }
    setter.call(input, value);
    input.dispatchEvent(new InputEvent("beforeinput", { bubbles: true }));
    input.dispatchEvent(
      new InputEvent("input", { bubbles: true, data: value }),
    );
    input.dispatchEvent(new Event("input", { bubbles: true }));
    input.dispatchEvent(new Event("change", { bubbles: true }));
  });
}

async function press(element: HTMLElement) {
  await act(async () => {
    element.dispatchEvent(
      new PointerEvent("pointerdown", { bubbles: true, button: 0 }),
    );
    element.dispatchEvent(
      new MouseEvent("mousedown", { bubbles: true, button: 0 }),
    );
    element.dispatchEvent(
      new MouseEvent("mouseup", { bubbles: true, button: 0 }),
    );
    element.dispatchEvent(
      new MouseEvent("click", { bubbles: true, button: 0 }),
    );
  });
}

function findInputByValue(container: HTMLElement, value: string) {
  const input = Array.from(
    container.querySelectorAll<HTMLInputElement>("input"),
  ).find((element) => element.value === value);
  if (!input) {
    throw new Error(`input with value ${value} not found`);
  }
  return input;
}
