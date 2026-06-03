import { Boxes, Menu, Plus, Workflow } from "lucide-react";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardAction,
  CardContent,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { ScrollArea } from "@/components/ui/scroll-area";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";

import type { PaletteBlockKind } from "./modeler-flow-graph";

import {
  beginModelerBlockDrag,
  clearModelerBlockDrag,
  MODELER_BLOCK_DRAG_MIME,
  MODELER_PALETTE,
} from "./modeler-flow-graph";

export function ModelerPalette(props: {
  flowNames: string[];
  selectedFlowName: string;
  onSelectFlow: (flowName: string) => void;
  onAddBlock: (kind: PaletteBlockKind) => void;
  onTogglePalette: () => void;
}) {
  return (
    <div className="flex h-full flex-col gap-4">
      <Card className="gap-4 py-4">
        <CardHeader className="flex flex-row items-center justify-between gap-2 px-4">
          <CardTitle className="flex items-center gap-2 text-xs tracking-[0.2em] text-muted-foreground uppercase">
            <Workflow className="size-3.5" />
            Flow
          </CardTitle>
          <CardAction className="self-auto justify-self-auto">
            <Button
              type="button"
              size="icon"
              variant="ghost"
              className="size-8"
              aria-label="Hide block selector"
              title="Hide block selector"
              onClick={props.onTogglePalette}
            >
              <Menu />
            </Button>
          </CardAction>
        </CardHeader>
        <CardContent className="px-4">
          <Select
            name="modeler-flow"
            value={props.selectedFlowName}
            onValueChange={props.onSelectFlow}
            disabled={props.flowNames.length === 0}
          >
            <SelectTrigger
              id="modeler-flow-select"
              className="w-full"
              aria-label="Flow"
            >
              <SelectValue placeholder="Select flow" />
            </SelectTrigger>
            <SelectContent>
              {props.flowNames.map((flowName) => (
                <SelectItem key={flowName} value={flowName}>
                  {flowName}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
          <div className="mt-3 flex flex-wrap gap-2">
            <Badge variant="secondary">{props.flowNames.length} flows</Badge>
            {props.selectedFlowName ? (
              <Badge variant="outline">{props.selectedFlowName}</Badge>
            ) : null}
          </div>
        </CardContent>
      </Card>

      <Card className="min-h-0 flex-1 gap-4 overflow-hidden py-4">
        <CardHeader className="px-4">
          <CardTitle className="flex items-center gap-2 text-xs tracking-[0.2em] text-muted-foreground uppercase">
            <Boxes className="size-3.5" />
            Blocks
          </CardTitle>
        </CardHeader>
        <CardContent className="min-h-0 flex-1 px-4">
          <ScrollArea className="h-full min-h-0 pr-3">
            <div className="grid gap-2 pb-1">
              {MODELER_PALETTE.map((item) => (
                <Button
                  key={item.kind}
                  type="button"
                  variant="secondary"
                  className="h-auto cursor-grab justify-between rounded-xl px-3 py-3 text-left active:cursor-grabbing"
                  draggable
                  onDragStart={(event) => {
                    beginModelerBlockDrag(item.kind);
                    event.dataTransfer.effectAllowed = "copy";
                    event.dataTransfer.setData(
                      MODELER_BLOCK_DRAG_MIME,
                      item.kind,
                    );
                    event.dataTransfer.setData("text/plain", item.kind);
                  }}
                  onDragEnd={clearModelerBlockDrag}
                  onClick={() => props.onAddBlock(item.kind)}
                >
                  <span className="min-w-0">
                    <span className="block text-sm font-semibold">
                      {item.label}
                    </span>
                    <span className="block text-xs whitespace-normal text-muted-foreground">
                      {item.description}
                    </span>
                  </span>
                  <Plus className="shrink-0" />
                </Button>
              ))}
            </div>
          </ScrollArea>
        </CardContent>
      </Card>
    </div>
  );
}
