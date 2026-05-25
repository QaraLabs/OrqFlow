import { Boxes, Plus, Workflow } from "lucide-react";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { ScrollArea } from "@/components/ui/scroll-area";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";

import type { PaletteBlockKind } from "./modeler-flow-graph";

import { MODELER_PALETTE } from "./modeler-flow-graph";

export function ModelerPalette(props: {
  flowNames: string[];
  selectedFlowName: string;
  onSelectFlow: (flowName: string) => void;
  onAddBlock: (kind: PaletteBlockKind) => void;
}) {
  return (
    <div className="flex h-full flex-col gap-4">
      <Card className="rounded-2xl border-border/70 bg-card/70 p-4 shadow-sm">
        <div className="mb-3 flex items-center gap-2 text-xs font-semibold tracking-[0.2em] text-muted-foreground uppercase">
          <Workflow className="h-3.5 w-3.5" />
          Flow
        </div>
        <Select
          value={props.selectedFlowName}
          onValueChange={props.onSelectFlow}
          disabled={props.flowNames.length === 0}
        >
          <SelectTrigger className="w-full">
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
      </Card>

      <Card className="min-h-0 flex-1 overflow-hidden rounded-2xl border-border/70 bg-card/70 p-4 shadow-sm">
        <div className="mb-3 flex items-center gap-2 text-xs font-semibold tracking-[0.2em] text-muted-foreground uppercase">
          <Boxes className="h-3.5 w-3.5" />
          Blocks
        </div>
        <ScrollArea className="h-full min-h-0 pr-3">
          <div className="grid gap-2 pb-1">
            {MODELER_PALETTE.map((item) => (
              <Button
                key={item.kind}
                type="button"
                variant="secondary"
                className="h-auto justify-between rounded-xl px-3 py-3 text-left"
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
                <Plus className="h-4 w-4 shrink-0" />
              </Button>
            ))}
          </div>
        </ScrollArea>
      </Card>
    </div>
  );
}
