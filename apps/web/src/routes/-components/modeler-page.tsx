import {
  AlertTriangle,
  Boxes,
  Home,
  Menu,
  PanelRight,
  PanelRightOpen,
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
  Sheet,
  SheetContent,
  SheetDescription,
  SheetHeader,
  SheetTitle,
} from "@/components/ui/sheet";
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

import { ModelerFlowCanvas } from "./flow-canvas";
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
  const [contractDirty, setContractDirty] = useState(false);
  const [layoutDirty, setLayoutDirty] = useState(false);
  const [selectedImportIndex, setSelectedImportIndex] = useState(0);
  const [selectedFlowName, setSelectedFlowName] = useState("");
  const [selectedBlockId, setSelectedBlockId] = useState("");
  const [selectedEdgeId, setSelectedEdgeId] = useState("");
  const [paletteOpen, setPaletteOpen] = useState(true);
  const [workbenchOpen, setWorkbenchOpen] = useState(true);
  const [mobilePaletteOpen, setMobilePaletteOpen] = useState(false);
  const [mobileWorkbenchOpen, setMobileWorkbenchOpen] = useState(false);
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
  const saveLayout = useSaveModelerLayoutMutation({
    onSuccess: (next) => {
      void persistBrowserManagedSource(next);
      setDocumentDraft(next.document ?? null);
      setDocumentBaseHash(next.sourceHash);
      setContractDirty(false);
      setLayoutDirty(false);
      setEditorError("");
    },
    onError: (error) => {
      setEditorError(
        error instanceof Error ? error.message : "failed to save workflow",
      );
    },
  });
  const saveDocument = useSaveModelerDocumentMutation({
    onSuccess: (next) => {
      void persistBrowserManagedSource(next);
      setDocumentDraft(next.document ?? null);
      setDocumentBaseHash(next.sourceHash);
      setContractDirty(false);
      setLayoutDirty(false);
      setEditorError("");
    },
    onError: (error) => {
      setEditorError(
        error instanceof Error ? error.message : "failed to save document",
      );
    },
  });
  const canSaveContract =
    Boolean(documentDraft) &&
    Boolean(documentState.data?.valid) &&
    contractDirty;
  const canSaveLayout =
    Boolean(documentDraft) &&
    layoutDirty &&
    (contractDirty ? Boolean(documentState.data?.valid) : true);
  const canSave = canSaveContract || canSaveLayout;
  const canSaveLayoutOnly = canSaveLayout && !contractDirty;
  const documentDirty = contractDirty || layoutDirty;

  const flowNames = useMemo(
    () => (documentDraft ? buildFlowNames(documentDraft) : []),
    [documentDraft],
  );
  const activeFlowName =
    selectedFlowName ||
    documentDraft?.flows?.[0]?.name ||
    documentState.data?.definition.name ||
    "";
  const saveContractValidationMessage =
    contractDirty && !documentState.data?.valid
      ? "Fix validation issues before saving contract updates."
      : "";
  const contractValidationIssue =
    documentState.data?.issues?.[0]?.message ?? "";
  const canvasBlocks = useMemo(
    () => buildFlowBlocksFromDocument(documentDraft, activeFlowName),
    [activeFlowName, documentDraft],
  );

  function replaceFlowBlocks(
    nextBlocks: typeof canvasBlocks,
    dirtyKind: "contract" | "layout",
  ) {
    if (!documentDraft || !activeFlowName) {
      return;
    }
    setDocumentDraft(
      applyBlocksToDocumentFlow(documentDraft, activeFlowName, nextBlocks),
    );
    if (dirtyKind === "contract") {
      setContractDirty(true);
    } else {
      setLayoutDirty(true);
    }
  }

  function persistDocument(next: OrqDocument) {
    setDocumentDraft(next);
    setContractDirty(true);
  }

  function saveDraft() {
    if (!documentDraft) {
      return;
    }
    if (contractDirty) {
      if (!documentState.data?.valid) {
        setEditorError("Fix validation issues before saving contract updates.");
        return;
      }
      saveDocument.mutate({
        sourceHash: documentBaseHash,
        document: documentDraft,
      });
      return;
    }
    if (layoutDirty) {
      saveLayout.mutate({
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
      return;
    }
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
    setContractDirty(false);
    setLayoutDirty(false);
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
    "grid min-h-0 flex-1 gap-3 p-2 sm:p-3 lg:gap-4 lg:p-4",
    paletteOpen && workbenchOpen
      ? "lg:grid-cols-[18rem_minmax(0,1fr)_26rem]"
      : paletteOpen
        ? "lg:grid-cols-[18rem_minmax(0,1fr)_3.5rem]"
        : workbenchOpen
          ? "lg:grid-cols-[3.5rem_minmax(0,1fr)_26rem]"
          : "lg:grid-cols-[3.5rem_minmax(0,1fr)_3.5rem]",
  );

  function moveBlock(blockId: string, position: { x: number; y: number }) {
    replaceFlowBlocks(
      updateBlockLayout(canvasBlocks, blockId, position),
      "layout",
    );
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
      "layout",
    );
  }

  function addBlock(
    kind: PaletteBlockKind,
    position?: { x: number; y: number },
  ) {
    if (!documentDraft || !activeFlowName) {
      return;
    }
    const nextBlock = createPaletteBlock(
      documentDraft,
      activeFlowName,
      kind,
      canvasBlocks,
      position,
    );
    replaceFlowBlocks([...canvasBlocks, nextBlock], "contract");
    setSelectedBlockId(nextBlock.id);
    setSelectedEdgeId("");
    setInspectorTab("selection");
    setMobilePaletteOpen(false);
    setMobileWorkbenchOpen(false);
  }

  function connectBlocks(from: string, to: string) {
    replaceFlowBlocks(connectFlowBlocks(canvasBlocks, from, to), "contract");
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
      "contract",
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
      setContractDirty(false);
      setLayoutDirty(false);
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
    <main className="flex h-[100dvh] flex-col overflow-hidden bg-background text-foreground">
      <ModelerEditorHeader
        activeFlowName={activeFlowName}
        workflowPath={state.data?.workflowPath}
        documentDirty={documentDirty}
        contractDirty={contractDirty}
        layoutDirty={layoutDirty}
        documentValid={documentState.data?.valid}
        saving={saveLayout.isPending || saveDocument.isPending}
        fetching={state.isFetching || documentState.isFetching}
        canAutoLayout={canvasBlocks.length > 0}
        canSaveContract={canSaveContract}
        canSaveLayout={canSaveLayout}
        canSave={canSave}
        canSaveLayoutOnly={canSaveLayoutOnly}
        error={editorError || ""}
        validationMessage={contractValidationIssue}
        isContractSaveBlocked={Boolean(saveContractValidationMessage)}
        onHome={() => setView("home")}
        onOpenPalette={() => setMobilePaletteOpen(true)}
        onOpenWorkbench={() => setMobileWorkbenchOpen(true)}
        onAutoLayout={applyAutoLayout}
        onSave={saveDraft}
        onReload={() => void reloadFromDisk()}
      />

      <div className={editorGridClassName}>
        {paletteOpen ? (
          <aside className="hidden min-h-0 lg:block">
            <ModelerPalette
              flowNames={flowNames}
              selectedFlowName={activeFlowName}
              onSelectFlow={setSelectedFlowName}
              onAddBlock={addBlock}
              onTogglePalette={() => setPaletteOpen(false)}
            />
          </aside>
        ) : (
          <aside className="hidden min-h-0 lg:block">
            <Button
              type="button"
              size="icon"
              variant="secondary"
              className="size-10"
              aria-label="Show block selector"
              title="Show block selector"
              onClick={() => setPaletteOpen(true)}
            >
              <Menu />
            </Button>
          </aside>
        )}

        <section className="relative min-h-0 overflow-hidden rounded-lg border border-border/70 bg-card/30">
          <ModelerFlowCanvas
            blocks={canvasBlocks}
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
            onDropBlock={addBlock}
          />
        </section>

        {workbenchOpen ? (
          <aside className="hidden min-h-0 lg:block">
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
                persistDocument(next);
              }}
              onChangeEdge={changeEdge}
              onToggleWorkbench={() => setWorkbenchOpen(false)}
            />
          </aside>
        ) : (
          <aside className="hidden min-h-0 justify-end lg:flex">
            <Button
              type="button"
              size="icon"
              variant="secondary"
              className="size-10"
              aria-label="Show right panel"
              title="Show right panel"
              onClick={() => setWorkbenchOpen(true)}
            >
              <PanelRightOpen />
            </Button>
          </aside>
        )}
      </div>
      <Sheet open={mobilePaletteOpen} onOpenChange={setMobilePaletteOpen}>
        <SheetContent side="bottom" className="h-[82dvh] gap-0 p-0 lg:hidden">
          <SheetHeader className="border-b border-border px-4 py-3">
            <SheetTitle>Blocks</SheetTitle>
            <SheetDescription>
              Select a block or drag it onto the canvas.
            </SheetDescription>
          </SheetHeader>
          <div className="min-h-0 flex-1 p-3">
            <ModelerPalette
              flowNames={flowNames}
              selectedFlowName={activeFlowName}
              onSelectFlow={setSelectedFlowName}
              onAddBlock={addBlock}
              onTogglePalette={() => setMobilePaletteOpen(false)}
            />
          </div>
        </SheetContent>
      </Sheet>
      <Sheet open={mobileWorkbenchOpen} onOpenChange={setMobileWorkbenchOpen}>
        <SheetContent side="bottom" className="h-[82dvh] gap-0 p-0 lg:hidden">
          <SheetHeader className="border-b border-border px-4 py-3">
            <SheetTitle>Inspector</SheetTitle>
            <SheetDescription>
              Edit selection, imports, and contract metadata.
            </SheetDescription>
          </SheetHeader>
          <div className="min-h-0 flex-1 p-3">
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
                persistDocument(next);
              }}
              onChangeEdge={changeEdge}
              onToggleWorkbench={() => setMobileWorkbenchOpen(false)}
            />
          </div>
        </SheetContent>
      </Sheet>
    </main>
  );
}

function ModelerEditorHeader(props: {
  activeFlowName: string;
  workflowPath?: string;
  documentDirty: boolean;
  contractDirty: boolean;
  layoutDirty: boolean;
  documentValid?: boolean;
  saving: boolean;
  fetching: boolean;
  canAutoLayout: boolean;
  canSave: boolean;
  canSaveContract: boolean;
  canSaveLayout: boolean;
  canSaveLayoutOnly: boolean;
  isContractSaveBlocked: boolean;
  validationMessage?: string;
  error: string;
  onHome: () => void;
  onOpenPalette: () => void;
  onOpenWorkbench: () => void;
  onAutoLayout: () => void;
  onSave: () => void;
  onReload: () => void;
}) {
  const saveLabel = props.contractDirty
    ? "Save contract"
    : props.layoutDirty
      ? "Save layout"
      : "Save";
  const statusLabel = props.documentDirty
    ? props.contractDirty
      ? "Unsaved contract"
      : props.layoutDirty
        ? "Unsaved layout"
        : "Unsaved changes"
    : "Workflow synced";
  const alertMessage = props.isContractSaveBlocked
    ? props.validationMessage?.trim()
      ? props.validationMessage
      : "Fix validation issues before saving contract updates."
    : props.error;
  return (
    <header className="shrink-0 border-b bg-background/95 px-3 py-2 backdrop-blur sm:px-4 sm:py-3">
      <div className="flex min-w-0 flex-col gap-2 lg:flex-row lg:items-center lg:gap-3">
        <div className="min-w-0 flex-1">
          <div className="flex min-w-0 items-center gap-2 text-sm font-semibold">
            <span className="shrink-0">OrqFlow Modeler</span>
            {props.activeFlowName ? (
              <Badge variant="outline" className="max-w-full min-w-0 truncate">
                Flow: {props.activeFlowName}
              </Badge>
            ) : null}
          </div>
          <div className="truncate text-xs text-muted-foreground">
            {props.workflowPath ?? "Loading workflow..."}
          </div>
        </div>
        <div className="flex min-w-0 items-center gap-2 overflow-x-auto pb-1 lg:overflow-visible lg:pb-0">
          <Button size="sm" variant="secondary" onClick={props.onHome}>
            <Home data-icon="inline-start" />
            <span className="hidden sm:inline">Home</span>
          </Button>
          <Button
            type="button"
            size="sm"
            variant="secondary"
            className="lg:hidden"
            onClick={props.onOpenPalette}
          >
            <Boxes data-icon="inline-start" />
            Blocks
          </Button>
          <Button
            type="button"
            size="sm"
            variant="secondary"
            className="lg:hidden"
            onClick={props.onOpenWorkbench}
          >
            <PanelRight data-icon="inline-start" />
            Inspector
          </Button>
          <Button
            size="sm"
            variant="secondary"
            onClick={props.onAutoLayout}
            disabled={!props.canAutoLayout}
          >
            <Sparkles data-icon="inline-start" />
            <span className="hidden sm:inline">Auto layout</span>
            <span className="sm:hidden">Layout</span>
          </Button>
          <Button
            size="sm"
            variant={props.documentDirty ? "default" : "secondary"}
            aria-label={
              props.saving ? "Saving workflow" : `${saveLabel} changes`
            }
            onClick={props.onSave}
            disabled={!props.documentDirty || props.saving || !props.canSave}
          >
            <Save data-icon="inline-start" />
            {props.saving ? "Saving..." : saveLabel}
          </Button>
          <Button
            size="sm"
            variant="secondary"
            disabled={props.fetching}
            onClick={props.onReload}
          >
            <RefreshCcw data-icon="inline-start" />
            <span className="hidden sm:inline">Reload from disk</span>
            <span className="sm:hidden">Reload</span>
          </Button>
          <Separator orientation="vertical" className="hidden h-7 lg:block" />
          <Badge variant={props.documentDirty ? "default" : "secondary"}>
            {statusLabel}
          </Badge>
          <ThemeToggle />
        </div>
      </div>
      {alertMessage ? (
        <Alert variant="destructive" className="mt-3 max-w-4xl">
          <AlertTriangle />
          <AlertTitle>Workflow needs attention</AlertTitle>
          <AlertDescription>{alertMessage}</AlertDescription>
        </Alert>
      ) : null}
      {props.canSaveLayoutOnly &&
      !props.isContractSaveBlocked &&
      !props.documentValid ? (
        <Alert className="mt-3 max-w-4xl">
          <AlertTriangle />
          <AlertTitle>Workflow has validation issues</AlertTitle>
          <AlertDescription>
            Contract changes are blocked, but layout changes can still be saved.
          </AlertDescription>
        </Alert>
      ) : null}
    </header>
  );
}
