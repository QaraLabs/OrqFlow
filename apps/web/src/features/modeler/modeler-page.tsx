import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useEffect, useReducer } from "react";

import { getJSON, putJSON } from "@/api/client";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { FlowCanvas } from "./flow-canvas";
import { layoutBlocks } from "./flow-layout";
import {
  initialModelerDraftState,
  modelerDraftReducer,
  type ModelerState,
} from "./modeler-state";

export function ModelerPage() {
  const queryClient = useQueryClient();
  const [draft, dispatch] = useReducer(
    modelerDraftReducer,
    initialModelerDraftState,
  );
  const state = useQuery({
    queryKey: ["modeler-workflow"],
    queryFn: () => getJSON<ModelerState>("/api/v1/modeler/workflow"),
    refetchInterval: 1500,
  });
  const save = useMutation({
    mutationFn: () =>
      putJSON<ModelerState>("/api/v1/modeler/layout", {
        flow: state.data?.definition.name,
        sourceHash: draft.baseHash,
        blocks: layoutBlocks(draft.blocks).map((node) => ({
          blockId: node.block.id,
          x: node.x,
          y: node.y,
        })),
      }),
    onSuccess: (next) => {
      dispatch({ type: "saved", state: next });
      queryClient.setQueryData(["modeler-workflow"], next);
    },
    onError: (error) => {
      dispatch({
        type: "save-failed",
        message:
          error instanceof Error ? error.message : "failed to save layout",
      });
    },
  });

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
        <Card className="absolute left-5 top-5 z-20 flex max-w-[calc(100vw-2.5rem)] flex-wrap items-center gap-2 rounded-2xl border-border bg-card/90 p-2 text-card-foreground shadow-xl backdrop-blur">
          <div className="px-3 py-1">
            <div className="text-sm font-semibold tracking-tight">
              OrqFlow Modeler
            </div>
            <div className="max-w-[42rem] truncate text-[11px] text-muted-foreground">
              {state.data?.workflowPath ?? "Loading workflow..."}
            </div>
          </div>
          <Button
            size="sm"
            variant="secondary"
            onClick={applyAutoLayout}
            disabled={draft.blocks.length === 0}
          >
            Auto layout
          </Button>
          <Button
            size="sm"
            onClick={() => save.mutate()}
            disabled={!draft.dirty || save.isPending || !state.data?.valid}
          >
            {save.isPending ? "Saving..." : "Save layout"}
          </Button>
          <Button
            size="sm"
            variant="secondary"
            disabled={!draft.dirty}
            onClick={() => dispatch({ type: "reload", state: state.data })}
          >
            Reload from disk
          </Button>
          <span className="rounded-full border border-border bg-muted px-3 py-1 text-xs text-muted-foreground">
            {draft.dirty ? "Unsaved local layout" : "Synced"}
          </span>
        </Card>
        <Card className="absolute bottom-5 right-5 z-20 w-[22rem] rounded-2xl border-border bg-card/90 p-4 text-sm shadow-xl backdrop-blur">
          {selectedBlock ? (
            <div className="space-y-2">
              <div className="text-xs font-semibold uppercase tracking-[0.2em] text-muted-foreground">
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
          <Card className="absolute bottom-5 left-5 z-20 max-w-xl rounded-2xl border-destructive bg-card/95 p-4 text-sm text-card-foreground shadow-xl">
            <div className="font-semibold text-destructive">
              Workflow needs attention
            </div>
            <div className="mt-1 text-muted-foreground">
              {draft.conflict || state.data?.issues?.[0]?.message}
            </div>
          </Card>
        ) : null}
      </div>
    </main>
  );
}
