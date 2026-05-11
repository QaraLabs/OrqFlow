import {
  AlertTriangle,
  GitBranch,
  RefreshCcw,
  Save,
  Sparkles,
} from "lucide-react";
import { useEffect, useReducer } from "react";

import { ThemeToggle } from "@/components/theme-toggle";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import {
  useModelerWorkflowQuery,
  useSaveModelerLayoutMutation,
} from "@/lib/api/modeler";

import { FlowCanvas } from "./flow-canvas";
import { layoutBlocks } from "./flow-layout";
import { initialModelerDraftState, modelerDraftReducer } from "./modeler-state";

export function ModelerPage() {
  const [draft, dispatch] = useReducer(
    modelerDraftReducer,
    initialModelerDraftState,
  );
  const state = useModelerWorkflowQuery();
  const save = useSaveModelerLayoutMutation({
    onSuccess: (next) => {
      dispatch({ type: "saved", state: next });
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
    });
  }

  useEffect(() => {
    dispatch({ type: "remote", state: state.data });
  }, [state.data]);

  const selectedBlock = draft.blocks.find(
    (block) => block.id === draft.selectedBlockId,
  );

  function moveBlock(blockId: string, position: { x: number; y: number }) {
    dispatch({ type: "move-block", blockId, position });
  }

  function applyAutoLayout() {
    dispatch({ type: "auto-layout" });
  }

  return (
    <main className="flex h-screen flex-col overflow-hidden bg-background text-foreground">
      <div className="relative min-h-0 flex-1 px-3 py-3">
        <FlowCanvas
          blocks={draft.blocks}
          mode="modeler"
          onMoveBlock={moveBlock}
          onSelectBlock={(blockId) =>
            dispatch({ type: "select-block", blockId })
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
            disabled={!draft.dirty}
            onClick={() => dispatch({ type: "reload", state: state.data })}
          >
            <RefreshCcw className="mr-2 h-4 w-4" />
            Reload from disk
          </Button>
          <Badge variant={draft.dirty ? "outline" : "secondary"}>
            {draft.dirty ? "Unsaved local layout" : "Synced"}
          </Badge>
          <ThemeToggle />
        </Card>
        <Card className="absolute right-5 bottom-5 z-20 w-[22rem] rounded-md border-border bg-card/95 p-4 text-sm shadow-xl backdrop-blur">
          {selectedBlock ? (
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
