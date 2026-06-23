import { GitBranch, MessageSquareText, Route, Trash2 } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Checkbox } from "@/components/ui/checkbox";
import { Field, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";

import type { WorkflowBlock, WorkflowEdge } from "./types";

export function ModelerSelectionPanel(props: {
  selectedBlock?: WorkflowBlock;
  selectedEdge?: WorkflowEdge;
  selectedEdgeSource?: WorkflowBlock;
  selectedEdgeTarget?: WorkflowBlock;
  onChangeEdge: (
    updates: Partial<
      Pick<WorkflowEdge, "annotation" | "condition" | "default" | "loopRole">
    >,
  ) => void;
}) {
  if (props.selectedEdge) {
    const sourceKind = props.selectedEdgeSource?.kind;
    const gatewayRoute =
      sourceKind === "exclusive_gateway" ||
      sourceKind === "inclusive_gateway" ||
      sourceKind === "loop_gateway" ||
      sourceKind === "choose" ||
      sourceKind === "fork" ||
      sourceKind === "race" ||
      sourceKind === "repeat";
    const defaultCapable =
      sourceKind === "exclusive_gateway" ||
      sourceKind === "inclusive_gateway" ||
      sourceKind === "choose";
    return (
      <div className="space-y-3">
        <div className="flex items-center gap-2 text-xs font-semibold tracking-[0.2em] text-muted-foreground uppercase">
          <MessageSquareText className="h-3.5 w-3.5" />
          Selected line
        </div>
        <div>
          <div className="truncate font-semibold">
            {props.selectedEdgeSource?.title ?? props.selectedEdge.from}
          </div>
          <div className="truncate text-muted-foreground">
            {"->"} {props.selectedEdgeTarget?.title ?? props.selectedEdge.to}
          </div>
        </div>
        {gatewayRoute ? (
          <div className="space-y-3 rounded-lg border border-border/70 bg-muted/30 p-3">
            <div className="flex items-center gap-2 text-xs font-semibold tracking-[0.2em] text-muted-foreground uppercase">
              <Route className="h-3.5 w-3.5" />
              Route
            </div>
            {sourceKind === "loop_gateway" || sourceKind === "repeat" ? (
              <Field>
                <FieldLabel className="flex items-center gap-2 text-foreground">
                  <GitBranch className="h-3.5 w-3.5" />
                  Loop role
                </FieldLabel>
                <Select
                  value={
                    props.selectedEdge.loopRole ??
                    (sourceKind === "repeat" ? "again" : "repeat")
                  }
                  onValueChange={(value) =>
                    props.onChangeEdge({
                      loopRole: value as "again" | "repeat" | "exit",
                    })
                  }
                >
                  <SelectTrigger className="w-full">
                    <SelectValue placeholder="Select route role" />
                  </SelectTrigger>
                  <SelectContent>
                    {sourceKind === "repeat" ? (
                      <SelectItem value="again">again</SelectItem>
                    ) : (
                      <SelectItem value="repeat">repeat</SelectItem>
                    )}
                    <SelectItem value="exit">exit</SelectItem>
                  </SelectContent>
                </Select>
              </Field>
            ) : null}
            <Field>
              <FieldLabel
                htmlFor="selected-edge-condition"
                className="text-foreground"
              >
                Condition
              </FieldLabel>
              <Input
                id="selected-edge-condition"
                value={props.selectedEdge.condition ?? ""}
                placeholder={
                  defaultCapable ? "items != null" : "Optional route condition"
                }
                onChange={(event) =>
                  props.onChangeEdge({ condition: event.target.value })
                }
              />
            </Field>
            {defaultCapable ? (
              <Field>
                <FieldLabel
                  htmlFor="selected-edge-default"
                  className="flex items-center gap-2 text-sm text-foreground"
                >
                  <Checkbox
                    id="selected-edge-default"
                    checked={props.selectedEdge.default === true}
                    onChange={(event) =>
                      props.onChangeEdge({ default: event.target.checked })
                    }
                  />
                  Default route
                </FieldLabel>
              </Field>
            ) : null}
          </div>
        ) : null}
        <Textarea
          value={props.selectedEdge.annotation ?? ""}
          maxLength={180}
          rows={4}
          placeholder="Add line text"
          className="min-h-24 resize-none text-sm"
          onChange={(event) =>
            props.onChangeEdge({ annotation: event.target.value })
          }
        />
        <div className="flex items-center justify-between gap-2">
          <span className="text-xs text-muted-foreground tabular-nums">
            {(props.selectedEdge.annotation ?? "").length}/180
          </span>
          <Button
            type="button"
            size="sm"
            variant="secondary"
            disabled={!props.selectedEdge.annotation}
            onClick={() => props.onChangeEdge({ annotation: "" })}
          >
            <Trash2 className="mr-2 h-4 w-4" />
            Clear
          </Button>
        </div>
      </div>
    );
  }

  if (props.selectedBlock) {
    return (
      <div className="space-y-2">
        <div className="text-xs font-semibold tracking-[0.2em] text-muted-foreground uppercase">
          Selected block
        </div>
        <div className="font-semibold">{props.selectedBlock.title}</div>
        <div className="text-muted-foreground">{props.selectedBlock.id}</div>
        <div className="font-mono text-xs text-muted-foreground">
          x={props.selectedBlock.layout?.x ?? "auto"}, y=
          {props.selectedBlock.layout?.y ?? "auto"}
        </div>
      </div>
    );
  }

  return (
    <div className="text-muted-foreground">
      Drag blocks to edit layout. Hover lines to highlight source and target.
    </div>
  );
}
