import type {
  OrqBackend,
  OrqCube,
  OrqDocument,
  OrqEnum,
  OrqField,
  OrqFlow,
  OrqImport,
  OrqImportState,
  OrqReceiver,
  OrqRelation,
  OrqStruct,
} from "./types";

export type ContractSection =
  | "overview"
  | "options"
  | "backends"
  | "schema"
  | "enums"
  | "receivers"
  | "cubes"
  | "flows";

export type ReferenceOption = {
  value: string;
  label: string;
  source: "local" | "import";
  kind: string;
};

export const CONTRACT_SECTIONS: Array<{
  value: ContractSection;
  label: string;
}> = [
  { value: "overview", label: "Overview" },
  { value: "options", label: "Options" },
  { value: "backends", label: "Backends" },
  { value: "schema", label: "Schema" },
  { value: "enums", label: "Enums" },
  { value: "receivers", label: "Receivers" },
  { value: "cubes", label: "Cubes" },
  { value: "flows", label: "Flows" },
];

export const STRUCT_KIND_OPTIONS = [
  "entity",
  "type",
  "event",
  "command",
] as const;

export function cloneDocument(document: OrqDocument | null) {
  if (!document) {
    return null;
  }
  return JSON.parse(JSON.stringify(document)) as OrqDocument;
}

export function createEmptyImport(): OrqImport {
  return {
    path: "./shared.orq",
    alias: "shared",
  };
}

export function createEmptyBackend(): OrqBackend {
  return {
    name: "backend",
    sources: [],
  };
}

export function createEmptyStruct(kind: OrqStruct["kind"] = "type"): OrqStruct {
  return {
    kind,
    name: kind === "entity" ? "Customer" : `New${capitalize(kind)}`,
    fields: [createEmptyField()],
    relations: [],
  };
}

export function createEmptyField(): OrqField {
  return {
    name: "field_name",
    type: {
      name: "string",
    },
    tag: 1,
    attributes: [],
  };
}

export function createEmptyRelation(): OrqRelation {
  return {
    name: "related_items",
    target: {
      name: "RelatedType",
      repeated: true,
    },
    localField: "id",
    remoteType: "RelatedType",
    remoteField: "owner_id",
  };
}

export function createEmptyEnum(): OrqEnum {
  return {
    name: "NewStatus",
    values: [
      {
        name: "STATUS_UNSPECIFIED",
        value: 0,
      },
    ],
  };
}

export function createEmptyReceiver(): OrqReceiver {
  return {
    name: "ReceiveRequest",
    accepts: "Request",
    returns: "Response",
    emits: [],
  };
}

export function createEmptyCube(): OrqCube {
  return {
    name: "CalculateDecision",
    input: "Request",
    output: "Decision",
    errors: [],
    onErrors: [],
  };
}

export function createEmptyFlow(): OrqFlow {
  return {
    name: "main",
    receiver: "ReceiveRequest",
    returns: "Response",
  };
}

export function updateDocumentList<
  TKey extends keyof OrqDocument,
  T extends NonNullable<OrqDocument[TKey]> extends Array<infer Item>
    ? Item
    : never,
>(document: OrqDocument, key: TKey, index: number, updater: (item: T) => T) {
  const current = documentList<TKey, T>(document, key);
  const entries = current.map((item, itemIndex) =>
    itemIndex === index ? updater(item) : item,
  );
  return {
    ...document,
    [key]: entries,
  };
}

export function appendDocumentListItem<
  TKey extends keyof OrqDocument,
  T extends NonNullable<OrqDocument[TKey]> extends Array<infer Item>
    ? Item
    : never,
>(document: OrqDocument, key: TKey, item: T) {
  const current = documentList<TKey, T>(document, key);
  return {
    ...document,
    [key]: [...current, item] as T[],
  };
}

export function removeDocumentListItem<
  TKey extends keyof OrqDocument,
  T extends NonNullable<OrqDocument[TKey]> extends Array<infer Item>
    ? Item
    : never,
>(document: OrqDocument, key: TKey, index: number) {
  const current = documentList<TKey, T>(document, key);
  return {
    ...document,
    [key]: current.filter((_, itemIndex) => itemIndex !== index),
  };
}

export function buildTypeReferenceOptions(
  document: OrqDocument,
  importStates: OrqImportState[],
) {
  const local: ReferenceOption[] = [
    ...builtinTypeOptions(),
    ...(document.aliases ?? []).map((item) => ({
      value: item.name,
      label: item.name,
      source: "local" as const,
      kind: "alias",
    })),
    ...(document.structs ?? []).map((item) => ({
      value: item.name,
      label: item.name,
      source: "local" as const,
      kind: item.kind,
    })),
    ...(document.enums ?? []).map((item) => ({
      value: item.name,
      label: item.name,
      source: "local" as const,
      kind: "enum",
    })),
  ];
  const imported = buildImportedReferenceOptions(importStates, [
    "alias",
    "entity",
    "type",
    "event",
    "command",
    "enum",
  ]);
  return dedupeReferenceOptions([...local, ...imported]);
}

export function buildReceiverReferenceOptions(
  document: OrqDocument,
  importStates: OrqImportState[],
) {
  return dedupeReferenceOptions([
    ...(document.receivers ?? []).map((item) => ({
      value: item.name,
      label: item.name,
      source: "local" as const,
      kind: "receiver",
    })),
    ...buildImportedReferenceOptions(importStates, ["receiver"]),
  ]);
}

export function buildCubeReferenceOptions(importStates: OrqImportState[]) {
  return dedupeReferenceOptions(
    buildImportedReferenceOptions(importStates, ["cube"]),
  );
}

export function buildBackendOptions(document: OrqDocument) {
  return (document.backends?.entries ?? []).map((item) => item.name);
}

export function buildFlowNames(document: OrqDocument) {
  return (document.flows ?? []).map((item) => item.name);
}

export function inferImportDraftKind(path: string) {
  const normalized = path.trim().toLowerCase();
  if (!normalized) {
    return "local" as const;
  }
  if (
    normalized.startsWith("./") ||
    normalized.startsWith("../") ||
    normalized.startsWith("/") ||
    normalized.startsWith("~/")
  ) {
    return "local" as const;
  }
  return "remote" as const;
}

function buildImportedReferenceOptions(
  importStates: OrqImportState[],
  allowedKinds?: string[],
) {
  return importStates.flatMap((importState) =>
    (importState.exportedDeclarations ?? [])
      .filter((item) => !allowedKinds || allowedKinds.includes(item.kind))
      .map((item) => ({
        value: importState.alias
          ? `${importState.alias}.${item.name}`
          : item.name,
        label: importState.alias
          ? `${importState.alias}.${item.name}`
          : item.name,
        source: "import" as const,
        kind: item.kind,
      })),
  );
}

function builtinTypeOptions(): ReferenceOption[] {
  return ["string", "bool", "bytes", "int32", "int64", "double", "float"].map(
    (item) => ({
      value: item,
      label: item,
      source: "local" as const,
      kind: "builtin",
    }),
  );
}

function dedupeReferenceOptions(options: ReferenceOption[]) {
  const seen = new Set<string>();
  return options.filter((item) => {
    const key = `${item.kind}:${item.value}`;
    if (seen.has(key)) {
      return false;
    }
    seen.add(key);
    return true;
  });
}

function capitalize(value: string) {
  return value.charAt(0).toUpperCase() + value.slice(1);
}

function documentList<
  TKey extends keyof OrqDocument,
  T extends NonNullable<OrqDocument[TKey]> extends Array<infer Item>
    ? Item
    : never,
>(document: OrqDocument, key: TKey): T[] {
  const current = document[key];
  return Array.isArray(current) ? (current.slice() as T[]) : [];
}
