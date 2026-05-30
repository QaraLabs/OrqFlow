import { AlertTriangle, ArrowRight, Link2, Plus, Trash2 } from "lucide-react";

import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { Separator } from "@/components/ui/separator";

import type { OrqImport, OrqImportState } from "./types";

import { inferImportDraftKind } from "./modeler-document";

export function ModelerImportsPanel(props: {
  imports: OrqImport[];
  importStates: OrqImportState[];
  selectedIndex: number;
  onSelect: (index: number) => void;
  onAdd: () => void;
  onRemove: (index: number) => void;
  onOpen: (importState: OrqImportState | undefined) => void;
  onUpdate: (index: number, field: "path" | "alias", value: string) => void;
}) {
  const selectedImport = props.imports.at(props.selectedIndex);
  const selectedState = selectedImport
    ? props.importStates.find(
        (item) =>
          item.alias === selectedImport.alias &&
          item.path === selectedImport.path,
      )
    : undefined;
  const derivedKind = selectedImport
    ? inferImportDraftKind(selectedImport.path)
    : "local";

  return (
    <div className="space-y-4">
      <div className="flex items-center justify-between gap-2">
        <div className="flex items-center gap-2 text-xs font-semibold tracking-[0.2em] text-muted-foreground uppercase">
          <Link2 className="h-3.5 w-3.5" />
          Imports
        </div>
        <Button
          type="button"
          size="sm"
          variant="secondary"
          onClick={props.onAdd}
        >
          <Plus className="mr-2 h-4 w-4" />
          Add
        </Button>
      </div>

      <div className="space-y-2">
        {props.imports.length === 0 ? (
          <div className="rounded-md border border-dashed border-border px-3 py-4 text-sm text-muted-foreground">
            No imports yet. Relative paths stay editable. GitHub or other remote
            paths remain read-only but their declarations still appear in
            reference pickers.
          </div>
        ) : (
          props.imports.map((item, index) => {
            const importState = props.importStates.find(
              (candidate) =>
                candidate.alias === item.alias && candidate.path === item.path,
            );
            const draftKind = inferImportDraftKind(item.path);
            return (
              <button
                key={`${item.alias}:${item.path}:${index}`}
                type="button"
                className={`w-full rounded-md border px-3 py-3 text-left transition ${
                  index === props.selectedIndex
                    ? "border-primary bg-primary/5"
                    : "border-border bg-background hover:bg-accent/30"
                }`}
                onClick={() => props.onSelect(index)}
              >
                <div className="flex items-center justify-between gap-2">
                  <div className="min-w-0">
                    <div className="truncate font-semibold">
                      {item.alias || "alias"}
                    </div>
                    <div className="truncate text-xs text-muted-foreground">
                      {item.path || "path"}
                    </div>
                  </div>
                  <div className="flex items-center gap-2">
                    <Badge variant="outline">{draftKind}</Badge>
                    <Badge
                      variant={importState?.editable ? "secondary" : "outline"}
                    >
                      {importState?.editable ? "editable" : "read-only"}
                    </Badge>
                  </div>
                </div>
              </button>
            );
          })
        )}
      </div>

      {selectedImport !== undefined ? (
        <div className="space-y-3">
          <Separator />
          <div className="grid gap-3">
            <div className="grid gap-1.5">
              <label className="text-xs font-medium text-muted-foreground">
                Alias
              </label>
              <Input
                value={selectedImport.alias}
                placeholder="shared"
                onChange={(event) =>
                  props.onUpdate(
                    props.selectedIndex,
                    "alias",
                    event.target.value,
                  )
                }
              />
            </div>
            <div className="grid gap-1.5">
              <label className="text-xs font-medium text-muted-foreground">
                Path
              </label>
              <Input
                value={selectedImport.path}
                placeholder="./shared.orq or github.com/org/repo/path.orq"
                onChange={(event) =>
                  props.onUpdate(
                    props.selectedIndex,
                    "path",
                    event.target.value,
                  )
                }
              />
            </div>
            <div className="rounded-md border border-border bg-background px-3 py-2 text-xs text-muted-foreground">
              {derivedKind === "local"
                ? "Local relative or filesystem imports can be opened and edited visually."
                : "Remote imports stay read-only. Their exported declarations can still be referenced from the current document."}
            </div>
            <div className="flex flex-wrap items-center gap-2">
              <Button
                type="button"
                size="sm"
                variant="secondary"
                disabled={
                  !selectedState?.editable || !selectedState.resolvedPath
                }
                onClick={() => props.onOpen(selectedState)}
              >
                <ArrowRight className="mr-2 h-4 w-4" />
                Open imported file
              </Button>
              <Button
                type="button"
                size="sm"
                variant="ghost"
                onClick={() => props.onRemove(props.selectedIndex)}
              >
                <Trash2 className="mr-2 h-4 w-4" />
                Remove
              </Button>
            </div>
            {selectedState?.resolvedPath ? (
              <div className="text-xs text-muted-foreground">
                Resolved: {selectedState.resolvedPath}
              </div>
            ) : null}
            {selectedState?.error ? (
              <Alert variant="destructive">
                <AlertTriangle className="mr-2 inline h-4 w-4" />
                <AlertTitle>Import is unresolved</AlertTitle>
                <AlertDescription>{selectedState.error}</AlertDescription>
              </Alert>
            ) : null}
            {selectedState?.exportedDeclarations?.length ? (
              <div className="space-y-2">
                <div className="text-xs font-semibold tracking-[0.2em] text-muted-foreground uppercase">
                  Exported declarations
                </div>
                <div className="flex flex-wrap gap-2">
                  {selectedState.exportedDeclarations.map((item) => (
                    <Badge
                      key={`${item.kind}:${item.name}`}
                      variant="outline"
                      className="gap-1"
                    >
                      <span>
                        {selectedImport.alias ? `${selectedImport.alias}.` : ""}
                        {item.name}
                      </span>
                      <span className="text-[10px] text-muted-foreground uppercase">
                        {item.kind}
                      </span>
                    </Badge>
                  ))}
                </div>
              </div>
            ) : null}
          </div>
        </div>
      ) : null}
    </div>
  );
}
