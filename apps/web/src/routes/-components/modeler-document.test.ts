import { describe, expect, it } from "vitest";

import type { OrqDocument, OrqImportState } from "./types";

import {
  buildReceiverReferenceOptions,
  buildTypeReferenceOptions,
  inferImportDraftKind,
} from "./modeler-document";

const documentFixture: OrqDocument = {
  syntax: "v1",
  package: "orders",
  aliases: [
    {
      name: "CustomerId",
      targetType: { name: "string" },
    },
  ],
  structs: [
    {
      kind: "type",
      name: "OrderRequest",
      fields: [],
    },
  ],
  receivers: [
    {
      name: "ReceiveOrder",
      accepts: "OrderRequest",
    },
  ],
  flows: [],
};

const importStates: OrqImportState[] = [
  {
    path: "./shared.orq",
    alias: "shared",
    kind: "local",
    editable: true,
    exportedDeclarations: [
      { name: "SharedType", kind: "type" },
      { name: "SharedReceiver", kind: "receiver" },
    ],
  },
];

describe("modeler document helpers", () => {
  it("keeps imported alias-qualified references in type options", () => {
    expect(
      buildTypeReferenceOptions(documentFixture, importStates).map(
        (item) => item.value,
      ),
    ).toEqual(
      expect.arrayContaining([
        "CustomerId",
        "OrderRequest",
        "shared.SharedType",
      ]),
    );
  });

  it("includes imported receivers in receiver reference options", () => {
    expect(
      buildReceiverReferenceOptions(documentFixture, importStates).map(
        (item) => item.value,
      ),
    ).toEqual(
      expect.arrayContaining(["ReceiveOrder", "shared.SharedReceiver"]),
    );
  });

  it("treats relative imports as local and external paths as remote", () => {
    expect(inferImportDraftKind("./shared.orq")).toBe("local");
    expect(inferImportDraftKind("github.com/acme/shared/workflow.orq")).toBe(
      "remote",
    );
  });
});
