import { Card } from "@/components/ui/card";
import { ScrollArea } from "@/components/ui/scroll-area";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";

import type {
  OrqDocument,
  OrqImport,
  OrqImportState,
  WorkflowBlock,
  WorkflowEdge,
} from "./types";

import { ModelerContractEditor } from "./modeler-contract-editor";
import { ModelerImportsPanel } from "./modeler-imports-panel";
import { ModelerSelectionPanel } from "./modeler-selection-panel";

export function ModelerWorkbench(props: {
  tab: string;
  imports: OrqImport[];
  importStates: OrqImportState[];
  document: OrqDocument | null;
  selectedImportIndex: number;
  selectedFlowName: string;
  previewFlowName: string;
  selectedBlock?: WorkflowBlock;
  selectedEdge?: WorkflowEdge;
  selectedEdgeSource?: WorkflowBlock;
  selectedEdgeTarget?: WorkflowBlock;
  onTabChange: (tab: string) => void;
  onSelectImport: (index: number) => void;
  onAddImport: () => void;
  onRemoveImport: (index: number) => void;
  onOpenImport: (importState: OrqImportState | undefined) => void;
  onUpdateImport: (
    index: number,
    field: "path" | "alias",
    value: string,
  ) => void;
  onSelectFlow: (flowName: string) => void;
  onDocumentChange: (document: OrqDocument) => void;
  onChangeEdge: (
    updates: Partial<
      Pick<WorkflowEdge, "annotation" | "condition" | "default" | "loopRole">
    >,
  ) => void;
}) {
  return (
    <Card className="flex h-full min-h-0 flex-col overflow-hidden rounded-2xl border-border/70 bg-card/70 text-sm shadow-sm">
      <div className="border-b border-border px-4 pt-4">
        <Tabs value={props.tab} onValueChange={props.onTabChange}>
          <TabsList className="grid w-full grid-cols-3">
            <TabsTrigger value="selection">Selection</TabsTrigger>
            <TabsTrigger value="imports">Imports</TabsTrigger>
            <TabsTrigger value="contract">Contract</TabsTrigger>
          </TabsList>
        </Tabs>
      </div>
      <ScrollArea className="min-h-0 flex-1">
        <div className="space-y-4 p-4">
          {props.tab === "selection" ? (
            <ModelerSelectionPanel
              selectedBlock={props.selectedBlock}
              selectedEdge={props.selectedEdge}
              selectedEdgeSource={props.selectedEdgeSource}
              selectedEdgeTarget={props.selectedEdgeTarget}
              onChangeEdge={props.onChangeEdge}
            />
          ) : null}
          {props.tab === "imports" ? (
            <ModelerImportsPanel
              imports={props.imports}
              importStates={props.importStates}
              selectedIndex={props.selectedImportIndex}
              onSelect={props.onSelectImport}
              onAdd={props.onAddImport}
              onRemove={props.onRemoveImport}
              onOpen={props.onOpenImport}
              onUpdate={props.onUpdateImport}
            />
          ) : null}
          {props.tab === "contract" ? (
            <ModelerContractEditor
              document={props.document}
              importStates={props.importStates}
              selectedFlowName={props.selectedFlowName}
              previewFlowName={props.previewFlowName}
              onSelectFlow={props.onSelectFlow}
              onChange={props.onDocumentChange}
            />
          ) : null}
        </div>
      </ScrollArea>
    </Card>
  );
}
