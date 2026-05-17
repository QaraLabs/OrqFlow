import type { ReactNode } from "react";

import {
  BookMarked,
  Boxes,
  Database,
  PlaySquare,
  RadioTower,
  Settings2,
} from "lucide-react";
import { useEffect, useMemo, useState } from "react";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";

import type {
  OrqCube,
  OrqDocument,
  OrqImportState,
  OrqReceiver,
} from "./types";
import type { ContractSection } from "./modeler-document";

import {
  appendDocumentListItem,
  buildBackendOptions,
  buildCubeReferenceOptions,
  buildFlowNames,
  buildReceiverReferenceOptions,
  buildTypeReferenceOptions,
  CONTRACT_SECTIONS,
  createEmptyCube,
  createEmptyFlow,
  createEmptyReceiver,
  removeDocumentListItem,
  updateDocumentList,
} from "./modeler-document";

type ContractEditorProps = {
  document: OrqDocument | null;
  importStates: OrqImportState[];
  selectedFlowName: string;
  previewFlowName: string;
  onSelectFlow: (flowName: string) => void;
  onChange: (document: OrqDocument) => void;
};

export function ModelerContractEditor(props: ContractEditorProps) {
  const [section, setSection] = useState<ContractSection>("overview");
  const [selectedReceiverIndex, setSelectedReceiverIndex] = useState(0);
  const [selectedCubeIndex, setSelectedCubeIndex] = useState(0);
  const [selectedFlowIndex, setSelectedFlowIndex] = useState(0);
  const doc = props.document;

  useEffect(() => {
    setSelectedReceiverIndex((current) =>
      clampIndex(current, doc?.receivers?.length ?? 0),
    );
    setSelectedCubeIndex((current) =>
      clampIndex(current, doc?.cubes?.length ?? 0),
    );
    setSelectedFlowIndex((current) =>
      clampIndex(current, doc?.flows?.length ?? 0),
    );
  }, [doc?.cubes?.length, doc?.flows?.length, doc?.receivers?.length]);

  const typeOptions = useMemo(
    () => (doc ? buildTypeReferenceOptions(doc, props.importStates) : []),
    [doc, props.importStates],
  );
  const receiverOptions = useMemo(
    () => (doc ? buildReceiverReferenceOptions(doc, props.importStates) : []),
    [doc, props.importStates],
  );
  const backendOptions = useMemo(
    () => (doc ? buildBackendOptions(doc) : []),
    [doc],
  );

  if (!doc) {
    return <div className="text-muted-foreground">Loading contract...</div>;
  }

  return (
    <div className="space-y-4">
      <div className="flex items-center gap-2 text-xs font-semibold tracking-[0.2em] text-muted-foreground uppercase">
        <BookMarked className="h-3.5 w-3.5" />
        Contract
      </div>

      <div className="grid grid-cols-2 gap-2">
        {CONTRACT_SECTIONS.map((item) => (
          <Button
            key={item.value}
            type="button"
            size="sm"
            variant={section === item.value ? "default" : "secondary"}
            className="justify-start"
            onClick={() => setSection(item.value)}
          >
            {item.label}
          </Button>
        ))}
      </div>

      {section === "overview" ? (
        <OverviewSection
          document={doc}
          selectedFlowName={props.selectedFlowName}
          previewFlowName={props.previewFlowName}
          onChange={props.onChange}
        />
      ) : null}
      {section === "options" ? (
        <OptionsSection document={doc} onChange={props.onChange} />
      ) : null}
      {section === "receivers" ? (
        <ReceiversSection
          document={doc}
          selectedIndex={selectedReceiverIndex}
          typeOptions={typeOptions.map((item) => item.value)}
          backendOptions={backendOptions}
          onSelect={setSelectedReceiverIndex}
          onChange={props.onChange}
        />
      ) : null}
      {section === "cubes" ? (
        <CubesSection
          document={doc}
          selectedIndex={selectedCubeIndex}
          typeOptions={typeOptions.map((item) => item.value)}
          cubeReferenceOptions={buildCubeReferenceOptions(
            props.importStates,
          ).map((item) => item.value)}
          backendOptions={backendOptions}
          onSelect={setSelectedCubeIndex}
          onChange={props.onChange}
        />
      ) : null}
      {section === "flows" ? (
        <FlowsSection
          document={doc}
          selectedIndex={selectedFlowIndex}
          receiverOptions={receiverOptions.map((item) => item.value)}
          previewFlowName={props.previewFlowName}
          selectedFlowName={props.selectedFlowName}
          onSelect={setSelectedFlowIndex}
          onSelectFlow={props.onSelectFlow}
          onChange={props.onChange}
        />
      ) : null}
      {section === "backends" ? (
        <BackendsSummary document={doc} onChange={props.onChange} />
      ) : null}
      {section === "schema" || section === "enums" ? (
        <CompactSummarySection
          icon={
            section === "schema" ? (
              <Database className="h-3.5 w-3.5" />
            ) : (
              <Boxes className="h-3.5 w-3.5" />
            )
          }
          title={section === "schema" ? "Schema declarations" : "Enums"}
          items={
            section === "schema"
              ? (doc.structs ?? []).map((item) => `${item.kind} ${item.name}`)
              : (doc.enums ?? []).map((item) => item.name)
          }
        />
      ) : null}
    </div>
  );
}

function OverviewSection(props: {
  document: OrqDocument;
  selectedFlowName: string;
  previewFlowName: string;
  onChange: (document: OrqDocument) => void;
}) {
  const facts = [
    { label: "Imports", value: String(props.document.imports?.length ?? 0) },
    {
      label: "Receivers",
      value: String(props.document.receivers?.length ?? 0),
    },
    { label: "Cubes", value: String(props.document.cubes?.length ?? 0) },
    { label: "Flows", value: String(props.document.flows?.length ?? 0) },
  ];

  return (
    <div className="space-y-4">
      <div className="grid gap-2">
        <InputCard
          label="Syntax"
          value={props.document.syntax}
          onChange={(value) =>
            props.onChange({ ...props.document, syntax: value })
          }
        />
        <InputCard
          label="Package"
          value={props.document.package}
          onChange={(value) =>
            props.onChange({ ...props.document, package: value })
          }
        />
      </div>
      <div className="grid gap-2">
        {facts.map((item) => (
          <div
            key={item.label}
            className="flex items-center justify-between gap-3 rounded-md border border-border bg-background px-3 py-2"
          >
            <span className="text-muted-foreground">{item.label}</span>
            <span className="font-medium">{item.value}</span>
          </div>
        ))}
      </div>
      <div className="rounded-md border border-border bg-background px-3 py-3 text-sm">
        <div className="mb-2 flex items-center gap-2">
          <PlaySquare className="h-4 w-4 text-primary" />
          Flow navigation
        </div>
        <div className="flex flex-wrap gap-2">
          {buildFlowNames(props.document).map((flowName) => (
            <Badge
              key={flowName}
              variant={
                flowName === props.selectedFlowName ? "default" : "outline"
              }
            >
              {flowName}
            </Badge>
          ))}
        </div>
        <div className="mt-3 text-xs text-muted-foreground">
          Canvas preview: {props.previewFlowName || "none"}
          {props.selectedFlowName &&
          props.selectedFlowName !== props.previewFlowName
            ? ` • editing metadata for ${props.selectedFlowName}`
            : ""}
        </div>
      </div>
    </div>
  );
}

function OptionsSection(props: {
  document: OrqDocument;
  onChange: (document: OrqDocument) => void;
}) {
  const optionRows = Object.entries(props.document.options ?? {});

  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-2 text-xs font-semibold tracking-[0.2em] text-muted-foreground uppercase">
          <Settings2 className="h-3.5 w-3.5" />
          Options
        </div>
        <Button
          type="button"
          size="sm"
          variant="secondary"
          onClick={() =>
            props.onChange({
              ...props.document,
              options: {
                ...(props.document.options ?? {}),
                java_package: "com.example.workflow",
              },
            })
          }
        >
          Add option
        </Button>
      </div>
      {optionRows.length === 0 ? (
        <div className="rounded-md border border-dashed border-border px-3 py-4 text-sm text-muted-foreground">
          No options yet.
        </div>
      ) : (
        optionRows.map(([key, value]) => (
          <div
            key={key}
            className="grid gap-2 rounded-md border border-border bg-background p-3"
          >
            <Input
              value={key}
              onChange={(event) =>
                props.onChange({
                  ...props.document,
                  options: renameOptionKey(
                    props.document.options ?? {},
                    key,
                    event.target.value,
                  ),
                })
              }
            />
            <Input
              value={value}
              onChange={(event) =>
                props.onChange({
                  ...props.document,
                  options: {
                    ...(props.document.options ?? {}),
                    [key]: event.target.value,
                  },
                })
              }
            />
            <div className="flex justify-end">
              <Button
                type="button"
                size="sm"
                variant="ghost"
                onClick={() =>
                  props.onChange({
                    ...props.document,
                    options: removeOptionKey(props.document.options ?? {}, key),
                  })
                }
              >
                Remove
              </Button>
            </div>
          </div>
        ))
      )}
    </div>
  );
}

function ReceiversSection(props: {
  document: OrqDocument;
  selectedIndex: number;
  typeOptions: string[];
  backendOptions: string[];
  onSelect: (index: number) => void;
  onChange: (document: OrqDocument) => void;
}) {
  const receivers = props.document.receivers ?? [];
  const selected = receivers.at(props.selectedIndex);

  return (
    <EntityEditorShell
      icon={<RadioTower className="h-3.5 w-3.5" />}
      title="Receivers"
      items={receivers.map((item) => item.name)}
      selectedIndex={props.selectedIndex}
      onSelect={props.onSelect}
      onAdd={() =>
        props.onChange(
          appendDocumentListItem(
            props.document,
            "receivers",
            createEmptyReceiver(),
          ),
        )
      }
      onRemove={() =>
        props.onChange(
          removeDocumentListItem(
            props.document,
            "receivers",
            props.selectedIndex,
          ),
        )
      }
    >
      {selected !== undefined ? (
        <ReceiverEditor
          receiver={selected}
          typeOptions={props.typeOptions}
          backendOptions={props.backendOptions}
          onChange={(next) =>
            props.onChange(
              updateDocumentList(
                props.document,
                "receivers",
                props.selectedIndex,
                () => next,
              ),
            )
          }
        />
      ) : null}
    </EntityEditorShell>
  );
}

function CubesSection(props: {
  document: OrqDocument;
  selectedIndex: number;
  typeOptions: string[];
  cubeReferenceOptions: string[];
  backendOptions: string[];
  onSelect: (index: number) => void;
  onChange: (document: OrqDocument) => void;
}) {
  const cubes = props.document.cubes ?? [];
  const selected = cubes.at(props.selectedIndex);

  return (
    <EntityEditorShell
      icon={<Boxes className="h-3.5 w-3.5" />}
      title="Cubes"
      items={cubes.map((item) => item.name)}
      selectedIndex={props.selectedIndex}
      onSelect={props.onSelect}
      onAdd={() =>
        props.onChange(
          appendDocumentListItem(props.document, "cubes", createEmptyCube()),
        )
      }
      onRemove={() =>
        props.onChange(
          removeDocumentListItem(props.document, "cubes", props.selectedIndex),
        )
      }
    >
      {selected !== undefined ? (
        <CubeEditor
          cube={selected}
          typeOptions={props.typeOptions}
          cubeReferenceOptions={props.cubeReferenceOptions}
          backendOptions={props.backendOptions}
          onChange={(next) =>
            props.onChange(
              updateDocumentList(
                props.document,
                "cubes",
                props.selectedIndex,
                () => next,
              ),
            )
          }
        />
      ) : null}
    </EntityEditorShell>
  );
}

function FlowsSection(props: {
  document: OrqDocument;
  selectedIndex: number;
  receiverOptions: string[];
  previewFlowName: string;
  selectedFlowName: string;
  onSelect: (index: number) => void;
  onSelectFlow: (flowName: string) => void;
  onChange: (document: OrqDocument) => void;
}) {
  const flows = props.document.flows ?? [];
  const selected = flows.at(props.selectedIndex);

  return (
    <EntityEditorShell
      icon={<PlaySquare className="h-3.5 w-3.5" />}
      title="Flows"
      items={flows.map((item) => item.name)}
      selectedIndex={props.selectedIndex}
      onSelect={(index) => {
        props.onSelect(index);
        const next = flows.at(index);
        if (next !== undefined) {
          props.onSelectFlow(next.name);
        }
      }}
      onAdd={() =>
        props.onChange(
          appendDocumentListItem(props.document, "flows", createEmptyFlow()),
        )
      }
      onRemove={() =>
        props.onChange(
          removeDocumentListItem(props.document, "flows", props.selectedIndex),
        )
      }
    >
      <div className="space-y-3">
        <div className="flex flex-wrap gap-2">
          {flows.map((flow) => (
            <Button
              key={flow.name}
              type="button"
              size="sm"
              variant={
                flow.name === props.selectedFlowName ? "default" : "secondary"
              }
              onClick={() => props.onSelectFlow(flow.name)}
            >
              {flow.name}
            </Button>
          ))}
        </div>
        {selected !== undefined ? (
          <div className="space-y-3 rounded-md border border-border bg-background p-3">
            <InputCard
              label="Flow name"
              value={selected.name}
              onChange={(value) =>
                props.onChange(
                  updateDocumentList(
                    props.document,
                    "flows",
                    props.selectedIndex,
                    (item) => ({
                      ...item,
                      name: value,
                    }),
                  ),
                )
              }
            />
            <SelectField
              label="Receiver"
              value={selected.receiver}
              options={props.receiverOptions}
              onChange={(value) =>
                props.onChange(
                  updateDocumentList(
                    props.document,
                    "flows",
                    props.selectedIndex,
                    (item) => ({
                      ...item,
                      receiver: value,
                    }),
                  ),
                )
              }
            />
            <InputCard
              label="Returns"
              value={selected.returns ?? ""}
              onChange={(value) =>
                props.onChange(
                  updateDocumentList(
                    props.document,
                    "flows",
                    props.selectedIndex,
                    (item) => ({
                      ...item,
                      returns: value || undefined,
                    }),
                  ),
                )
              }
              suggestions={props.receiverOptions}
            />
            <div className="rounded-md border border-border px-3 py-2 text-xs text-muted-foreground">
              {selected.name === props.previewFlowName
                ? "This flow is currently visible in the canvas preview."
                : "This flow metadata is editable now. Canvas preview still follows the currently loaded workflow definition."}
            </div>
          </div>
        ) : null}
      </div>
    </EntityEditorShell>
  );
}

function BackendsSummary(props: {
  document: OrqDocument;
  onChange: (document: OrqDocument) => void;
}) {
  const entries = props.document.backends?.entries ?? [];

  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between">
        <div className="text-xs font-semibold tracking-[0.2em] text-muted-foreground uppercase">
          Backends
        </div>
        <Button
          type="button"
          size="sm"
          variant="secondary"
          onClick={() =>
            props.onChange({
              ...props.document,
              backends: {
                declared: true,
                entries: [
                  ...entries,
                  {
                    name: "backend",
                    sources: [],
                    default: entries.length === 0,
                  },
                ],
              },
            })
          }
        >
          Add backend
        </Button>
      </div>
      <div className="grid gap-2">
        {entries.map((item, index) => (
          <div
            key={`${item.name}:${index}`}
            className="grid gap-2 rounded-md border border-border bg-background p-3"
          >
            <Input
              value={item.name}
              onChange={(event) =>
                props.onChange({
                  ...props.document,
                  backends: {
                    declared: true,
                    entries: entries.map((backend, itemIndex) =>
                      itemIndex === index
                        ? { ...backend, name: event.target.value }
                        : backend,
                    ),
                  },
                })
              }
            />
            <Input
              value={(item.sources ?? []).join(", ")}
              placeholder="http, grpc"
              onChange={(event) =>
                props.onChange({
                  ...props.document,
                  backends: {
                    declared: true,
                    entries: entries.map((backend, itemIndex) =>
                      itemIndex === index
                        ? {
                            ...backend,
                            sources: splitCsv(event.target.value),
                          }
                        : backend,
                    ),
                  },
                })
              }
            />
          </div>
        ))}
      </div>
    </div>
  );
}

function CompactSummarySection(props: {
  icon: ReactNode;
  title: string;
  items: string[];
}) {
  return (
    <div className="space-y-3">
      <div className="flex items-center gap-2 text-xs font-semibold tracking-[0.2em] text-muted-foreground uppercase">
        {props.icon}
        {props.title}
      </div>
      {props.items.length === 0 ? (
        <div className="rounded-md border border-dashed border-border px-3 py-4 text-sm text-muted-foreground">
          No declarations yet.
        </div>
      ) : (
        <div className="flex flex-wrap gap-2">
          {props.items.map((item) => (
            <Badge key={item} variant="outline">
              {item}
            </Badge>
          ))}
        </div>
      )}
    </div>
  );
}

function ReceiverEditor(props: {
  receiver: OrqReceiver;
  typeOptions: string[];
  backendOptions: string[];
  onChange: (receiver: OrqReceiver) => void;
}) {
  return (
    <div className="space-y-3 rounded-md border border-border bg-background p-3">
      <InputCard
        label="Receiver name"
        value={props.receiver.name}
        onChange={(value) => props.onChange({ ...props.receiver, name: value })}
      />
      <InputCard
        label="Accepts"
        value={props.receiver.accepts}
        suggestions={props.typeOptions}
        onChange={(value) =>
          props.onChange({ ...props.receiver, accepts: value })
        }
      />
      <InputCard
        label="Returns"
        value={props.receiver.returns ?? ""}
        suggestions={props.typeOptions}
        onChange={(value) =>
          props.onChange({
            ...props.receiver,
            returns: value || undefined,
          })
        }
      />
      <SelectField
        label="Backend"
        value={props.receiver.backend ?? "__none__"}
        options={["__none__", ...props.backendOptions]}
        onChange={(value) =>
          props.onChange({
            ...props.receiver,
            backend: value === "__none__" ? undefined : value,
          })
        }
      />
      <InputCard
        label="Emits"
        value={(props.receiver.emits ?? []).join(", ")}
        suggestions={props.typeOptions}
        onChange={(value) =>
          props.onChange({
            ...props.receiver,
            emits: splitCsv(value),
          })
        }
      />
    </div>
  );
}

function CubeEditor(props: {
  cube: OrqCube;
  typeOptions: string[];
  cubeReferenceOptions: string[];
  backendOptions: string[];
  onChange: (cube: OrqCube) => void;
}) {
  return (
    <div className="space-y-3 rounded-md border border-border bg-background p-3">
      <InputCard
        label="Cube name"
        value={props.cube.name}
        onChange={(value) => props.onChange({ ...props.cube, name: value })}
      />
      <InputCard
        label="Input"
        value={props.cube.input}
        suggestions={props.typeOptions}
        onChange={(value) => props.onChange({ ...props.cube, input: value })}
      />
      <InputCard
        label="Output"
        value={props.cube.output}
        suggestions={props.typeOptions}
        onChange={(value) => props.onChange({ ...props.cube, output: value })}
      />
      <SelectField
        label="Backend"
        value={props.cube.backend ?? "__none__"}
        options={["__none__", ...props.backendOptions]}
        onChange={(value) =>
          props.onChange({
            ...props.cube,
            backend: value === "__none__" ? undefined : value,
          })
        }
      />
      <InputCard
        label="Errors"
        value={(props.cube.errors ?? []).join(", ")}
        suggestions={props.typeOptions}
        onChange={(value) =>
          props.onChange({ ...props.cube, errors: splitCsv(value) })
        }
      />
      <InputCard
        label="On fail"
        value={props.cube.onFail ?? ""}
        suggestions={props.cubeReferenceOptions}
        onChange={(value) =>
          props.onChange({
            ...props.cube,
            onFail: value || undefined,
          })
        }
      />
    </div>
  );
}

function EntityEditorShell(props: {
  icon: ReactNode;
  title: string;
  items: string[];
  selectedIndex: number;
  onSelect: (index: number) => void;
  onAdd: () => void;
  onRemove: () => void;
  children: React.ReactNode;
}) {
  return (
    <div className="space-y-3">
      <div className="flex items-center justify-between">
        <div className="flex items-center gap-2 text-xs font-semibold tracking-[0.2em] text-muted-foreground uppercase">
          {props.icon}
          {props.title}
        </div>
        <Button
          type="button"
          size="sm"
          variant="secondary"
          onClick={props.onAdd}
        >
          Add
        </Button>
      </div>
      {props.items.length > 0 ? (
        <div className="flex flex-wrap gap-2">
          {props.items.map((item, index) => (
            <Button
              key={`${item}:${index}`}
              type="button"
              size="sm"
              variant={index === props.selectedIndex ? "default" : "secondary"}
              onClick={() => props.onSelect(index)}
            >
              {item}
            </Button>
          ))}
        </div>
      ) : (
        <div className="rounded-md border border-dashed border-border px-3 py-4 text-sm text-muted-foreground">
          No items yet.
        </div>
      )}
      {props.items.length > 0 ? (
        <div className="flex justify-end">
          <Button
            type="button"
            size="sm"
            variant="ghost"
            onClick={props.onRemove}
          >
            Remove
          </Button>
        </div>
      ) : null}
      {props.children}
    </div>
  );
}

function InputCard(props: {
  label: string;
  value: string;
  suggestions?: string[];
  onChange: (value: string) => void;
}) {
  const listId = `modeler-${props.label.toLowerCase().replace(/\s+/g, "-")}`;

  return (
    <div className="grid gap-1.5 rounded-md border border-border bg-background px-3 py-3">
      <label className="text-xs font-medium text-muted-foreground">
        {props.label}
      </label>
      <Input
        value={props.value}
        list={props.suggestions?.length ? listId : undefined}
        onChange={(event) => props.onChange(event.target.value)}
      />
      {props.suggestions?.length ? (
        <datalist id={listId}>
          {props.suggestions.map((item) => (
            <option key={item} value={item} />
          ))}
        </datalist>
      ) : null}
    </div>
  );
}

function SelectField(props: {
  label: string;
  value: string;
  options: string[];
  onChange: (value: string) => void;
}) {
  return (
    <div className="grid gap-1.5 rounded-md border border-border bg-background px-3 py-3">
      <label className="text-xs font-medium text-muted-foreground">
        {props.label}
      </label>
      <Select value={props.value} onValueChange={props.onChange}>
        <SelectTrigger className="w-full">
          <SelectValue />
        </SelectTrigger>
        <SelectContent>
          {props.options.map((item) => (
            <SelectItem key={item} value={item}>
              {item === "__none__" ? "None" : item}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </div>
  );
}

function clampIndex(index: number, length: number) {
  if (length === 0) {
    return 0;
  }
  return Math.min(index, Math.max(length - 1, 0));
}

function splitCsv(value: string) {
  return value
    .split(",")
    .map((item) => item.trim())
    .filter(Boolean);
}

function renameOptionKey(
  options: Record<string, string>,
  currentKey: string,
  nextKey: string,
) {
  if (currentKey === nextKey || !nextKey.trim()) {
    return options;
  }
  const next: Record<string, string> = {};
  for (const [key, value] of Object.entries(options)) {
    next[key === currentKey ? nextKey : key] = value;
  }
  return next;
}

function removeOptionKey(options: Record<string, string>, keyToRemove: string) {
  return Object.fromEntries(
    Object.entries(options).filter(([key]) => key !== keyToRemove),
  );
}
