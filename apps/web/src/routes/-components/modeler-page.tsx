import type { RefObject } from "react";

import {
  ArrowRight,
  AlertTriangle,
  Clock3,
  FileCode2,
  FolderOpen,
  GitBranch,
  Home,
  MessageSquareText,
  RefreshCcw,
  Save,
  Sparkles,
  Trash2,
} from "lucide-react";
import { useCallback, useEffect, useReducer, useRef, useState } from "react";

import type { OpenWorkflowContentPayload } from "@/lib/api/modeler";

import { ThemeToggle } from "@/components/theme-toggle";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import {
  useModelerHomeQuery,
  useModelerWorkflowQuery,
  useOpenModelerWorkflowContentMutation,
  useOpenModelerWorkflowMutation,
  useSaveModelerLayoutMutation,
} from "@/lib/api/modeler";

import type { ModelerState } from "./modeler-state";

import { FlowCanvas } from "./flow-canvas";
import { layoutBlocks } from "./flow-layout";
import { initialModelerDraftState, modelerDraftReducer } from "./modeler-state";

type BrowserFileHandle = {
  getFile: () => Promise<File>;
  createWritable?: () => Promise<{
    write: (content: string) => Promise<void>;
    close: () => Promise<void>;
  }>;
};

type BrowserOpenWindow = Window & {
  showOpenFilePicker?: (options?: {
    multiple?: boolean;
    types?: Array<{
      description: string;
      accept: Record<string, string[]>;
    }>;
  }) => Promise<BrowserFileHandle[]>;
};

export function ModelerPage() {
  const [view, setView] = useState<"home" | "editor">("home");
  const [manualPath, setManualPath] = useState("");
  const [openError, setOpenError] = useState("");
  const [browserFileHandle, setBrowserFileHandle] =
    useState<BrowserFileHandle | null>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);
  const [draft, dispatch] = useReducer(
    modelerDraftReducer,
    initialModelerDraftState,
  );
  const home = useModelerHomeQuery();
  const state = useModelerWorkflowQuery(view === "editor");
  const openWorkflow = useOpenModelerWorkflowMutation({
    onSuccess: (next) => {
      setBrowserFileHandle(null);
      setOpenError("");
      setView("editor");
      dispatch({ type: "saved", state: next });
    },
    onError: (error) => {
      setOpenError(
        error instanceof Error ? error.message : "failed to open workflow",
      );
    },
  });
  const openContent = useOpenModelerWorkflowContentMutation({
    onSuccess: (next) => {
      setOpenError("");
      setView("editor");
      dispatch({ type: "saved", state: next });
    },
    onError: (error) => {
      setOpenError(
        error instanceof Error ? error.message : "failed to open workflow",
      );
    },
  });
  const save = useSaveModelerLayoutMutation({
    onSuccess: (next) => {
      void persistBrowserManagedSource(next);
    },
    onError: (error) => {
      dispatch({
        type: "save-failed",
        message:
          error instanceof Error ? error.message : "failed to save layout",
      });
    },
  });

  function saveLayout() {
    save.mutate({
      flow: state.data?.definition.name,
      sourceHash: draft.baseHash,
      blocks: layoutBlocks(draft.blocks).map((node) => ({
        blockId: node.block.id,
        x: node.x,
        y: node.y,
      })),
      edges: draft.blocks.flatMap((block) =>
        (block.outgoing ?? []).map((edge) => ({
          edgeId: edge.id,
          from: edge.from,
          to: edge.to,
          annotation: edge.annotation ?? "",
        })),
      ),
    });
  }

  useEffect(() => {
    dispatch({ type: "remote", state: state.data });
  }, [state.data]);

  const selectedBlock = draft.blocks.find(
    (block) => block.id === draft.selectedBlockId,
  );
  const selectedEdge = draft.blocks
    .flatMap((block) => block.outgoing ?? [])
    .find((edge) => edge.id === draft.selectedEdgeId);
  const selectedEdgeSource = selectedEdge
    ? draft.blocks.find((block) => block.id === selectedEdge.from)
    : undefined;
  const selectedEdgeTarget = selectedEdge
    ? draft.blocks.find((block) => block.id === selectedEdge.to)
    : undefined;

  function moveBlock(blockId: string, position: { x: number; y: number }) {
    dispatch({ type: "move-block", blockId, position });
  }

  function applyAutoLayout() {
    dispatch({ type: "auto-layout" });
  }

  const reloadFromDisk = useCallback(async () => {
    const next = await state.refetch({ cancelRefetch: false });
    dispatch({ type: "reload", state: next.data });
  }, [state]);

  useEffect(() => {
    if (view !== "editor") {
      return;
    }
    function onKeyDown(event: KeyboardEvent) {
      if (
        !(event.ctrlKey || event.metaKey) ||
        event.key.toLowerCase() !== "z"
      ) {
        return;
      }
      if (event.shiftKey) {
        if (draft.redoBlocks.length === 0) {
          return;
        }
        event.preventDefault();
        dispatch({ type: "redo" });
        return;
      }
      if (draft.undoBlocks.length === 0) {
        return;
      }
      event.preventDefault();
      dispatch({ type: "undo" });
    }
    window.addEventListener("keydown", onKeyDown);
    return () => window.removeEventListener("keydown", onKeyDown);
  }, [draft.redoBlocks.length, draft.undoBlocks.length, view]);

  function openPath(path: string) {
    if (!path.trim()) {
      return;
    }
    openWorkflow.mutate(path.trim());
  }

  async function openBrowserFile() {
    const picker = (window as BrowserOpenWindow).showOpenFilePicker;
    if (picker) {
      try {
        const [handle] = await picker({
          multiple: false,
          types: [
            {
              description: "OrqFlow workflow",
              accept: { "text/plain": [".orq"] },
            },
          ],
        });
        await openFileHandle(handle);
      } catch (error) {
        if (error instanceof DOMException && error.name === "AbortError") {
          return;
        }
        setOpenError(
          error instanceof Error ? error.message : "failed to open workflow",
        );
      }
      return;
    }
    fileInputRef.current?.click();
  }

  async function openFileHandle(handle: BrowserFileHandle) {
    const file = await handle.getFile();
    setBrowserFileHandle(handle);
    await openFile(file);
  }

  async function openFile(file: File) {
    const payload: OpenWorkflowContentPayload = {
      name: file.name,
      content: await file.text(),
      lastModified: new Date(file.lastModified).toISOString(),
    };
    openContent.mutate(payload);
  }

  async function persistBrowserManagedSource(next: ModelerState) {
    if (!next.browserManaged) {
      dispatch({ type: "saved", state: next });
      return;
    }
    if (!next.sourceContent || !browserFileHandle?.createWritable) {
      dispatch({
        type: "save-failed",
        message:
          "Browser opened this workflow read-only. Reopen it in a browser that supports writing selected files.",
      });
      return;
    }
    try {
      const writable = await browserFileHandle.createWritable();
      await writable.write(next.sourceContent);
      await writable.close();
      dispatch({ type: "saved", state: next });
    } catch (error) {
      dispatch({
        type: "save-failed",
        message:
          error instanceof Error
            ? error.message
            : "failed to write workflow file",
      });
    }
  }

  if (view === "home") {
    return (
      <ModelerHome
        activeWorkflowPath={home.data?.activeWorkflowPath}
        recent={home.data?.recent ?? []}
        loading={home.isLoading}
        opening={openWorkflow.isPending || openContent.isPending}
        manualPath={manualPath}
        error={openError}
        fileInputRef={fileInputRef}
        onManualPathChange={setManualPath}
        onOpenBrowserFile={() => void openBrowserFile()}
        onBrowserFileSelected={(file) => void openFile(file)}
        onOpenPath={openPath}
      />
    );
  }

  return (
    <main className="flex h-screen flex-col overflow-hidden bg-background text-foreground">
      <div className="relative min-h-0 flex-1 px-3 py-3">
        <FlowCanvas
          blocks={draft.blocks}
          mode="modeler"
          onBeginBlockMove={() => dispatch({ type: "begin-local-edit" })}
          onMoveBlock={moveBlock}
          onSelectBlock={(blockId) =>
            dispatch({ type: "select-block", blockId })
          }
          onSelectEdge={(edge) =>
            dispatch({ type: "select-edge", edgeId: edge.edgeId })
          }
        />
        <Card className="absolute top-5 left-5 z-20 flex max-w-[calc(100vw-2.5rem)] flex-wrap items-center gap-2 rounded-md border-border bg-card/95 p-2 text-card-foreground shadow-xl backdrop-blur">
          <div className="flex min-w-0 items-center gap-3 px-2 py-1">
            <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-md border border-border bg-background">
              <GitBranch className="h-4 w-4 text-primary" />
            </div>
            <div className="min-w-0">
              <div className="text-sm font-semibold tracking-tight">
                OrqFlow Modeler
              </div>
              <div className="max-w-[42rem] truncate text-[11px] text-muted-foreground">
                {state.data?.workflowPath ?? "Loading workflow..."}
              </div>
            </div>
          </div>
          <Button size="sm" variant="secondary" onClick={() => setView("home")}>
            <Home className="mr-2 h-4 w-4" />
            Home
          </Button>
          <Button
            size="sm"
            variant="secondary"
            onClick={applyAutoLayout}
            disabled={draft.blocks.length === 0}
          >
            <Sparkles className="mr-2 h-4 w-4" />
            Auto layout
          </Button>
          <Button
            size="sm"
            onClick={saveLayout}
            disabled={!draft.dirty || save.isPending || !state.data?.valid}
          >
            <Save className="mr-2 h-4 w-4" />
            {save.isPending ? "Saving..." : "Save layout"}
          </Button>
          <Button
            size="sm"
            variant="secondary"
            disabled={state.isFetching}
            onClick={() => void reloadFromDisk()}
          >
            <RefreshCcw className="mr-2 h-4 w-4" />
            Reload from disk
          </Button>
          <Badge variant={draft.dirty ? "outline" : "secondary"}>
            {draft.dirty ? "Unsaved local layout" : "Synced"}
          </Badge>
        </Card>
        <div className="absolute top-5 right-5 z-20 rounded-md border border-border bg-card/95 p-1 text-card-foreground shadow-xl backdrop-blur">
          <ThemeToggle />
        </div>
        <Card className="absolute right-5 bottom-5 z-20 w-[22rem] rounded-md border-border bg-card/95 p-4 text-sm shadow-xl backdrop-blur">
          {selectedEdge ? (
            <div className="space-y-3">
              <div className="flex items-center gap-2 text-xs font-semibold tracking-[0.2em] text-muted-foreground uppercase">
                <MessageSquareText className="h-3.5 w-3.5" />
                Selected line
              </div>
              <div>
                <div className="truncate font-semibold">
                  {selectedEdgeSource?.title ?? selectedEdge.from}
                </div>
                <div className="truncate text-muted-foreground">
                  {"->"} {selectedEdgeTarget?.title ?? selectedEdge.to}
                </div>
              </div>
              <Textarea
                value={selectedEdge.annotation ?? ""}
                maxLength={180}
                rows={4}
                placeholder="Add line text"
                className="min-h-24 resize-none text-sm"
                onChange={(event) =>
                  dispatch({
                    type: "update-edge-annotation",
                    edgeId: selectedEdge.id,
                    annotation: event.target.value,
                  })
                }
              />
              <div className="flex items-center justify-between gap-2">
                <span className="text-xs text-muted-foreground tabular-nums">
                  {(selectedEdge.annotation ?? "").length}/180
                </span>
                <Button
                  type="button"
                  size="sm"
                  variant="secondary"
                  disabled={!selectedEdge.annotation}
                  onClick={() =>
                    dispatch({
                      type: "update-edge-annotation",
                      edgeId: selectedEdge.id,
                      annotation: "",
                    })
                  }
                >
                  <Trash2 className="mr-2 h-4 w-4" />
                  Clear
                </Button>
              </div>
            </div>
          ) : selectedBlock ? (
            <div className="space-y-2">
              <div className="text-xs font-semibold tracking-[0.2em] text-muted-foreground uppercase">
                Selected block
              </div>
              <div className="font-semibold">{selectedBlock.title}</div>
              <div className="text-muted-foreground">{selectedBlock.id}</div>
              <div className="font-mono text-xs text-muted-foreground">
                x={selectedBlock.layout?.x ?? "auto"}, y=
                {selectedBlock.layout?.y ?? "auto"}
              </div>
            </div>
          ) : (
            <div className="text-muted-foreground">
              Drag blocks to edit layout. Hover lines to highlight source and
              target.
            </div>
          )}
        </Card>
        {draft.conflict || !state.data?.valid ? (
          <Alert
            variant="destructive"
            className="absolute bottom-5 left-5 z-20 max-w-xl shadow-xl"
          >
            <AlertTriangle className="mr-2 inline h-4 w-4" />
            <AlertTitle>Workflow needs attention</AlertTitle>
            <AlertDescription>
              {draft.conflict || state.data?.issues?.[0]?.message}
            </AlertDescription>
          </Alert>
        ) : null}
      </div>
    </main>
  );
}

function ModelerHome(props: {
  activeWorkflowPath?: string;
  recent: {
    path: string;
    name: string;
    directory: string;
    openedAt: string;
    exists: boolean;
  }[];
  loading: boolean;
  opening: boolean;
  manualPath: string;
  error: string;
  fileInputRef: RefObject<HTMLInputElement | null>;
  onManualPathChange: (path: string) => void;
  onOpenBrowserFile: () => void;
  onBrowserFileSelected: (file: File) => void;
  onOpenPath: (path: string) => void;
}) {
  return (
    <main className="min-h-screen bg-background text-foreground">
      <div className="mx-auto flex min-h-screen w-full max-w-5xl flex-col gap-6 px-5 py-6">
        <header className="flex flex-wrap items-center justify-between gap-3 border-b border-border pb-5">
          <div className="flex min-w-0 items-center gap-3">
            <div className="flex h-10 w-10 shrink-0 items-center justify-center rounded-md border border-border bg-card">
              <GitBranch className="h-5 w-5 text-primary" />
            </div>
            <div className="min-w-0">
              <h1 className="text-xl font-semibold tracking-tight">
                OrqFlow Modeler
              </h1>
              <div className="truncate text-sm text-muted-foreground">
                Open a workflow source to edit its graph layout and line text.
              </div>
            </div>
          </div>
          <div className="flex items-center gap-2">
            <Button
              type="button"
              onClick={props.onOpenBrowserFile}
              disabled={props.opening}
            >
              <FolderOpen className="mr-2 h-4 w-4" />
              {props.opening ? "Opening..." : "Open"}
            </Button>
            <input
              ref={props.fileInputRef}
              type="file"
              accept=".orq"
              className="hidden"
              onChange={(event) => {
                const file = event.target.files?.[0];
                event.target.value = "";
                if (file) {
                  props.onBrowserFileSelected(file);
                }
              }}
            />
            <ThemeToggle />
          </div>
        </header>

        {props.error ? (
          <Alert variant="destructive">
            <AlertTriangle className="mr-2 inline h-4 w-4" />
            <AlertTitle>Workflow was not opened</AlertTitle>
            <AlertDescription>{props.error}</AlertDescription>
          </Alert>
        ) : null}

        <section className="grid gap-3">
          <div className="flex items-center justify-between gap-3">
            <div>
              <h2 className="text-sm font-semibold tracking-[0.18em] text-muted-foreground uppercase">
                Recent workflows
              </h2>
            </div>
            {props.activeWorkflowPath ? (
              <Badge variant="secondary">Active workflow ready</Badge>
            ) : null}
          </div>

          {props.loading ? (
            <Card className="rounded-md border-border p-4 text-sm text-muted-foreground">
              Loading recent workflows...
            </Card>
          ) : props.recent.length > 0 ? (
            <div className="grid gap-2">
              {props.recent.map((workflow) => (
                <Card
                  key={workflow.path}
                  className="rounded-md border-border bg-card p-3 text-card-foreground"
                >
                  <div className="flex min-w-0 items-center justify-between gap-3">
                    <div className="flex min-w-0 items-center gap-3">
                      <div className="flex h-9 w-9 shrink-0 items-center justify-center rounded-md border border-border bg-background">
                        <FileCode2 className="h-4 w-4 text-primary" />
                      </div>
                      <div className="min-w-0">
                        <div className="truncate text-sm font-semibold">
                          {workflow.name}
                        </div>
                        <div className="truncate text-xs text-muted-foreground">
                          {workflow.directory}
                        </div>
                        <div className="mt-1 flex items-center gap-2 text-[11px] text-muted-foreground">
                          <Clock3 className="h-3 w-3" />
                          {formatRecentTime(workflow.openedAt)}
                          {!workflow.exists ? (
                            <Badge variant="outline">missing</Badge>
                          ) : null}
                        </div>
                      </div>
                    </div>
                    <Button
                      type="button"
                      size="sm"
                      variant="secondary"
                      disabled={!workflow.exists || props.opening}
                      onClick={() => props.onOpenPath(workflow.path)}
                    >
                      <ArrowRight className="mr-2 h-4 w-4" />
                      Open
                    </Button>
                  </div>
                </Card>
              ))}
            </div>
          ) : (
            <Card className="rounded-md border-border p-4 text-sm text-muted-foreground">
              No workflows opened yet.
            </Card>
          )}
        </section>

        <section className="grid gap-3 border-t border-border pt-5">
          <h2 className="text-sm font-semibold tracking-[0.18em] text-muted-foreground uppercase">
            Open by path
          </h2>
          <div className="flex flex-col gap-2 sm:flex-row">
            <Input
              value={props.manualPath}
              placeholder="/path/to/workflow.orq"
              onChange={(event) => props.onManualPathChange(event.target.value)}
              onKeyDown={(event) => {
                if (event.key === "Enter") {
                  props.onOpenPath(props.manualPath);
                }
              }}
            />
            <Button
              type="button"
              variant="secondary"
              disabled={props.opening || !props.manualPath.trim()}
              onClick={() => props.onOpenPath(props.manualPath)}
            >
              <FileCode2 className="mr-2 h-4 w-4" />
              Open path
            </Button>
          </div>
        </section>
      </div>
    </main>
  );
}

function formatRecentTime(value: string) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return value;
  }
  return new Intl.DateTimeFormat(undefined, {
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
  }).format(date);
}
