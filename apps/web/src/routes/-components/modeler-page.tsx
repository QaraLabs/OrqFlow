import {
  AlertTriangle,
  Home,
  Menu,
  PanelRightClose,
  PanelRightOpen,
  PencilLine,
  RefreshCcw,
  Save,
  Sparkles,
} from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";

import type { OpenWorkflowContentPayload } from "@/lib/api/modeler";

import { ThemeToggle } from "@/components/theme-toggle";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Separator } from "@/components/ui/separator";
import {
  useModelerDocumentQuery,
  useModelerHomeQuery,
  useModelerWorkflowQuery,
  useOpenModelerWorkflowContentMutation,
  useOpenModelerWorkflowMutation,
  useSaveModelerDocumentMutation,
  useSaveModelerLayoutMutation,
} from "@/lib/api/modeler";
import { cn } from "@/lib/utils";

import type { PaletteBlockKind } from "./modeler-flow-graph";
import type { OrqDocument, OrqImportState } from "./types";

import { FlowCanvas } from "./flow-canvas";
import {
  buildFlowNames,
  cloneDocument,
  createEmptyImport,
} from "./modeler-document";
import {
  applyBlocksToDocumentFlow,
  buildFlowBlocksFromDocument,
  connectFlowBlocks,
  createPaletteBlock,
  updateBlockLayout,
  updateFlowEdgeDetails,
} from "./modeler-flow-graph";
import { ModelerHome } from "./modeler-home";
import { ModelerPalette } from "./modeler-palette";
import { canonicalLayoutPositions } from "./modeler-state";
import { ModelerWorkbench } from "./modeler-workbench";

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
  const [inspectorTab, setInspectorTab] = useState("selection");
  const [manualPath, setManualPath] = useState("");
  const [openError, setOpenError] = useState("");
  const [editorError, setEditorError] = useState("");
  const [documentDraft, setDocumentDraft] = useState<OrqDocument | null>(null);
  const [documentBaseHash, setDocumentBaseHash] = useState("");
  const [documentDirty, setDocumentDirty] = useState(false);
  const [selectedImportIndex, setSelectedImportIndex] = useState(0);
  const [selectedFlowName, setSelectedFlowName] = useState("");
  const [selectedBlockId, setSelectedBlockId] = useState("");
  const [selectedEdgeId, setSelectedEdgeId] = useState("");
  const [paletteOpen, setPaletteOpen] = useState(true);
  const [workbenchOpen, setWorkbenchOpen] = useState(true);
  const [browserFileHandle, setBrowserFileHandle] =
    useState<BrowserFileHandle | null>(null);
  const fileInputRef = useRef<HTMLInputElement>(null);
  const home = useModelerHomeQuery();
  const state = useModelerWorkflowQuery(view === "editor");
  const documentState = useModelerDocumentQuery(view === "editor");
  const openWorkflow = useOpenModelerWorkflowMutation({
    onSuccess: () => {
      setBrowserFileHandle(null);
      setOpenError("");
      setEditorError("");
      setView("editor");
      setInspectorTab("selection");
    },
    onError: (error) => {
      setOpenError(
        error instanceof Error ? error.message : "failed to open workflow",
      );
    },
  });
  const openContent = useOpenModelerWorkflowContentMutation({
    onSuccess: () => {
      setOpenError("");
      setEditorError("");
      setView("editor");
      setInspectorTab("selection");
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
      setEditorError(
        error instanceof Error ? error.message : "failed to save layout",
      );
    },
  });
  const saveDocument = useSaveModelerDocumentMutation({
    onSuccess: (next) => {
      void persistBrowserManagedSource(next);
      setDocumentDraft(next.document ?? null);
      setDocumentBaseHash(next.sourceHash);
      setDocumentDirty(false);
      setEditorError("");
    },
    onError: (error) => {
      setEditorError(
        error instanceof Error ? error.message : "failed to save document",
      );
    },
  });

  const flowNames = useMemo(
    () => (documentDraft ? buildFlowNames(documentDraft) : []),
    [documentDraft],
  );
  const activeFlowName =
    selectedFlowName ||
    documentDraft?.flows?.[0]?.name ||
    documentState.data?.definition.name ||
    "";
  const canvasBlocks = useMemo(
    () => buildFlowBlocksFromDocument(documentDraft, activeFlowName),
    [activeFlowName, documentDraft],
  );

  function replaceFlowBlocks(nextBlocks: typeof canvasBlocks) {
    if (!documentDraft || !activeFlowName) {
      return;
    }
    setDocumentDraft(
      applyBlocksToDocumentFlow(documentDraft, activeFlowName, nextBlocks),
    );
    setDocumentDirty(true);
  }

  function saveLayout() {
    save.mutate({
      flow: activeFlowName || state.data?.definition.name,
      sourceHash: documentBaseHash,
      blocks: canvasBlocks
        .filter((block) => block.layout)
        .map((block) => ({
          blockId: block.id,
          x: block.layout?.x ?? 0,
          y: block.layout?.y ?? 0,
        })),
    });
  }

  function persistDocument(next: OrqDocument) {
    setDocumentDraft(next);
    setDocumentDirty(true);
  }

  function saveDocumentDraft() {
    if (!documentDraft) {
      return;
    }
    saveDocument.mutate({
      sourceHash: documentBaseHash,
      document: documentDraft,
    });
  }

  function updateImport(index: number, field: "path" | "alias", value: string) {
    const next = cloneDocument(documentDraft);
    if (!next) {
      return;
    }
    next.imports ??= [];
    if (!next.imports[index]) {
      return;
    }
    next.imports[index] = {
      ...next.imports[index],
      [field]: value,
    };
    persistDocument(next);
  }

  function addImport() {
    const next = cloneDocument(documentDraft);
    if (!next) {
      return;
    }
    next.imports = [...(next.imports ?? []), createEmptyImport()];
    setSelectedImportIndex(next.imports.length - 1);
    persistDocument(next);
  }

  function removeImport(index: number) {
    const next = cloneDocument(documentDraft);
    if (!next?.imports?.length) {
      return;
    }
    next.imports = next.imports.filter((_, itemIndex) => itemIndex !== index);
    setSelectedImportIndex(Math.max(index - 1, 0));
    persistDocument(next);
  }

  function openImportedWorkflow(importState: OrqImportState | undefined) {
    if (!importState?.editable || !importState.resolvedPath) {
      return;
    }
    openWorkflow.mutate(importState.resolvedPath);
  }

  useEffect(() => {
    const remoteState = documentState.data;
    const remoteDocument = remoteState?.document;
    if (!remoteState || !remoteDocument) {
      return;
    }
    if (documentDirty) {
      if (
        documentBaseHash &&
        remoteState.sourceHash &&
        remoteState.sourceHash !== documentBaseHash
      ) {
        setEditorError(
          "Workflow changed on disk. Reload before saving to avoid overwriting another edit.",
        );
      }
      return;
    }
    setDocumentDraft(remoteDocument);
    setDocumentBaseHash(remoteState.sourceHash);
    setDocumentDirty(false);
    setSelectedImportIndex((current) =>
      Math.min(current, Math.max((remoteDocument.imports?.length ?? 1) - 1, 0)),
    );
    setSelectedFlowName((current) => {
      if (
        current &&
        (remoteDocument.flows ?? []).some((flow) => flow.name === current)
      ) {
        return current;
      }
      return (
        remoteDocument.flows?.find(
          (flow) => flow.name === remoteState.definition.name,
        )?.name ??
        remoteDocument.flows?.[0]?.name ??
        remoteState.definition.name
      );
    });
    setSelectedBlockId("");
    setSelectedEdgeId("");
    setEditorError("");
  }, [documentBaseHash, documentDirty, documentState.data]);

  const selectedBlock = canvasBlocks.find(
    (block) => block.id === selectedBlockId,
  );
  const selectedEdge = canvasBlocks
    .flatMap((block) => block.outgoing ?? [])
    .find((edge) => edge.id === selectedEdgeId);
  const selectedEdgeSource = selectedEdge
    ? canvasBlocks.find((block) => block.id === selectedEdge.from)
    : undefined;
  const selectedEdgeTarget = selectedEdge
    ? canvasBlocks.find((block) => block.id === selectedEdge.to)
    : undefined;
  const importDrafts = documentDraft?.imports ?? [];
  const editorGridClassName = cn(
    "grid min-h-0 flex-1 gap-4 p-4",
    paletteOpen && workbenchOpen
      ? "lg:grid-cols-[18rem_minmax(0,1fr)_26rem]"
      : paletteOpen
        ? "lg:grid-cols-[18rem_minmax(0,1fr)]"
        : workbenchOpen
          ? "lg:grid-cols-[minmax(0,1fr)_26rem]"
          : "lg:grid-cols-[minmax(0,1fr)]",
  );

  function moveBlock(blockId: string, position: { x: number; y: number }) {
    replaceFlowBlocks(updateBlockLayout(canvasBlocks, blockId, position));
  }

  function applyAutoLayout() {
    const positions = canonicalLayoutPositions(canvasBlocks);
    replaceFlowBlocks(
      canvasBlocks.map((block) => {
        const position = positions.get(block.id);
        return position
          ? {
              ...block,
              layout: { x: position.x, y: position.y },
            }
          : block;
      }),
    );
  }

  function addBlock(kind: PaletteBlockKind) {
    if (!documentDraft || !activeFlowName) {
      return;
    }
    const nextBlock = createPaletteBlock(
      documentDraft,
      activeFlowName,
      kind,
      canvasBlocks,
    );
    replaceFlowBlocks([...canvasBlocks, nextBlock]);
    setSelectedBlockId(nextBlock.id);
    setSelectedEdgeId("");
  }

  function connectBlocks(from: string, to: string) {
    replaceFlowBlocks(connectFlowBlocks(canvasBlocks, from, to));
    setSelectedBlockId("");
  }

  function changeEdge(
    updates: Partial<
      Pick<
        NonNullable<typeof selectedEdge>,
        "annotation" | "condition" | "default" | "loopRole"
      >
    >,
  ) {
    if (!selectedEdge) {
      return;
    }
    replaceFlowBlocks(
      updateFlowEdgeDetails(canvasBlocks, selectedEdge.id, updates),
    );
  }

  const reloadFromDisk = useCallback(async () => {
    const [, nextDocument] = await Promise.all([
      state.refetch({ cancelRefetch: false }),
      documentState.refetch({ cancelRefetch: false }),
    ]);
    if (nextDocument.data?.document) {
      setDocumentDraft(nextDocument.data.document);
      setDocumentBaseHash(nextDocument.data.sourceHash);
      setDocumentDirty(false);
      setSelectedBlockId("");
      setSelectedEdgeId("");
      setEditorError("");
      setSelectedFlowName(
        nextDocument.data.document.flows?.find(
          (flow) => flow.name === nextDocument.data.definition.name,
        )?.name ??
          nextDocument.data.document.flows?.[0]?.name ??
          nextDocument.data.definition.name,
      );
    }
  }, [documentState, state]);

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

  async function persistBrowserManagedSource(next: {
    browserManaged?: boolean;
    sourceContent?: string;
  }) {
    if (!next.browserManaged) {
      return;
    }
    if (!next.sourceContent || !browserFileHandle?.createWritable) {
      setEditorError(
        "Browser opened this workflow read-only. Reopen it in a browser that supports writing selected files.",
      );
      return;
    }
    try {
      const writable = await browserFileHandle.createWritable();
      await writable.write(next.sourceContent);
      await writable.close();
    } catch (error) {
      setEditorError(
        error instanceof Error
          ? error.message
          : "failed to write workflow file",
      );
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
      <header className="border-b border-border/70 bg-card/70 px-4 py-3 backdrop-blur">
        <div className="flex flex-wrap items-center gap-3">
          <Button
            type="button"
            size="icon"
            variant={paletteOpen ? "secondary" : "outline"}
            aria-label={
              paletteOpen ? "Hide block selector" : "Show block selector"
            }
            title={paletteOpen ? "Hide block selector" : "Show block selector"}
            onClick={() => setPaletteOpen((current) => !current)}
          >
            <Menu className="h-4 w-4" />
          </Button>
          <div className="min-w-0 flex-1">
            <div className="flex items-center gap-2 text-sm font-semibold">
              OrqFlow Modeler
            </div>
            <div className="truncate text-xs text-muted-foreground">
              {state.data?.workflowPath ?? "Loading workflow..."}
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
            disabled={canvasBlocks.length === 0}
          >
            <Sparkles className="mr-2 h-4 w-4" />
            Auto layout
          </Button>
          <Button
            size="sm"
            variant="secondary"
            onClick={saveLayout}
            disabled={save.isPending || canvasBlocks.length === 0}
          >
            <Save className="mr-2 h-4 w-4" />
            {save.isPending ? "Saving..." : "Save layout"}
          </Button>
          <Button
            size="sm"
            onClick={saveDocumentDraft}
            disabled={
              !documentDirty ||
              saveDocument.isPending ||
              !documentDraft ||
              !documentState.data?.valid
            }
          >
            <PencilLine className="mr-2 h-4 w-4" />
            {saveDocument.isPending ? "Saving..." : "Save contract"}
          </Button>
          <Button
            size="sm"
            variant="secondary"
            type="button"
            onClick={() => setWorkbenchOpen((current) => !current)}
            aria-label={workbenchOpen ? "Hide right panel" : "Show right panel"}
            title={workbenchOpen ? "Hide right panel" : "Show right panel"}
          >
            {workbenchOpen ? (
              <PanelRightClose className="mr-2 h-4 w-4" />
            ) : (
              <PanelRightOpen className="mr-2 h-4 w-4" />
            )}
            Inspector
          </Button>
          <Button
            size="sm"
            variant="secondary"
            disabled={state.isFetching || documentState.isFetching}
            onClick={() => void reloadFromDisk()}
          >
            <RefreshCcw className="mr-2 h-4 w-4" />
            Reload from disk
          </Button>
          <Separator orientation="vertical" className="hidden h-7 md:block" />
          <Badge variant={documentDirty ? "outline" : "secondary"}>
            {documentDirty ? "Unsaved contract" : "Contract synced"}
          </Badge>
          {activeFlowName ? (
            <Badge variant="outline">Flow: {activeFlowName}</Badge>
          ) : null}
          <ThemeToggle />
        </div>
        {editorError || !documentState.data?.valid ? (
          <Alert variant="destructive" className="mt-3 max-w-4xl shadow-sm">
            <AlertTriangle className="mr-2 inline h-4 w-4" />
            <AlertTitle>Workflow needs attention</AlertTitle>
            <AlertDescription>
              {editorError || documentState.data?.issues?.[0]?.message}
            </AlertDescription>
          </Alert>
        ) : null}
      </header>

      <div className={editorGridClassName}>
        {paletteOpen ? (
          <aside className="min-h-0">
            <ModelerPalette
              flowNames={flowNames}
              selectedFlowName={activeFlowName}
              onSelectFlow={setSelectedFlowName}
              onAddBlock={addBlock}
            />
          </aside>
        ) : null}

        <section className="relative min-h-0 overflow-hidden rounded-2xl border border-border/70 bg-card/30">
          <FlowCanvas
            blocks={canvasBlocks}
            mode="modeler"
            framed={false}
            onMoveBlock={moveBlock}
            onSelectBlock={(blockId) => {
              setSelectedBlockId(blockId);
              setSelectedEdgeId("");
              setInspectorTab("selection");
            }}
            onSelectEdge={(edge) => {
              setSelectedEdgeId(edge.edgeId);
              setSelectedBlockId("");
              setInspectorTab("selection");
            }}
            onConnect={(connection) =>
              connectBlocks(connection.from, connection.to)
            }
          />
        </section>

        {workbenchOpen ? (
          <aside className="min-h-0">
            <ModelerWorkbench
              tab={inspectorTab}
              imports={importDrafts}
              importStates={documentState.data?.imports ?? []}
              document={documentDraft}
              selectedImportIndex={selectedImportIndex}
              selectedFlowName={activeFlowName}
              previewFlowName={documentState.data?.definition.name ?? ""}
              selectedBlock={selectedBlock}
              selectedEdge={selectedEdge}
              selectedEdgeSource={selectedEdgeSource}
              selectedEdgeTarget={selectedEdgeTarget}
              onTabChange={setInspectorTab}
              onSelectImport={setSelectedImportIndex}
              onAddImport={addImport}
              onRemoveImport={removeImport}
              onOpenImport={openImportedWorkflow}
              onUpdateImport={updateImport}
              onSelectFlow={setSelectedFlowName}
              onDocumentChange={(next) => {
                setDocumentDraft(next);
                setDocumentDirty(true);
              }}
              onChangeEdge={changeEdge}
            />
          </aside>
        ) : null}
      </div>
    </main>
  );
}
