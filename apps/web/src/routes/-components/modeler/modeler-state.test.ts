import { describe, expect, it } from "vitest";

import {
  addBlock,
  connectBlocks,
  createBlankDefinition,
  deleteBlock,
  deleteEdge,
  exportModelerDefinition,
  parseModelerDefinition,
  updateBlock,
  updateBlockPosition,
  updateEdge,
} from "./modeler-state";

describe("lossless modeler graph state", () => {
  it("round-trips BPMN metadata, scopes, mappings, and unknown extension properties", () => {
    const source = {
      schemaVersion: "orqflow/v1",
      semantics: "bpmn",
      name: "Imported",
      entry: { schema: { type: "object" }, extension: { keep: true } },
      blocks: [
        {
          id: "startEvent_1",
          title: "Begin",
          kind: "start",
          sourceKind: "startEvent",
          position: { x: 7, y: 11, width: 36, height: 36 },
          extension: { vendor: "preserved" },
          outgoing: [
            {
              id: "flow_1",
              from: "startEvent_1",
              to: "task_1",
              condition: "approved",
            },
          ],
        },
        {
          id: "task_1",
          title: "Ship",
          kind: "service",
          sourceKind: "serviceTask",
          parentId: "sub_1",
          topic: "ship",
          inputMappings: [{ name: "order", expression: "$.order" }],
        },
      ],
      scopes: [
        {
          id: "sub_1",
          blocks: ["task_1"],
          interrupts: [{ target: "task_1", unknown: 4 }],
        },
      ],
    };
    const parsed = parseModelerDefinition(JSON.stringify(source));

    expect(JSON.parse(exportModelerDefinition(parsed))).toEqual(source);
    const edited = updateBlock(parsed, "task_1", { title: "Dispatch" });
    expect(edited.blocks[1]).toMatchObject({
      title: "Dispatch",
      sourceKind: "serviceTask",
      parentId: "sub_1",
      inputMappings: [{ name: "order", expression: "$.order" }],
    });
    expect(edited.blocks[0].outgoing?.[0].condition).toBe("approved");
  });

  it("rejects malformed graphs and duplicate stable IDs before editing", () => {
    expect(() => parseModelerDefinition("{")).toThrow();
    expect(() =>
      parseModelerDefinition(JSON.stringify({ name: "", blocks: [] })),
    ).toThrow("non-empty name");
    expect(() =>
      parseModelerDefinition(
        JSON.stringify({
          name: "x",
          blocks: [
            { id: "x", kind: "start" },
            { id: "x", kind: "finish" },
          ],
        }),
      ),
    ).toThrow("Duplicate block ID: x");
  });

  it("adds, connects, edits, and removes nodes without dropping unrelated graph data", () => {
    const base = createBlankDefinition();
    const withTask = addBlock(base, {
      id: "service",
      title: "Worker",
      kind: "service",
      topic: "work",
      extension: "keep",
    });
    const connected = connectBlocks(withTask, "start", "service", "new-route");
    const edited = updateEdge(connected, "new-route", {
      condition: "ready",
      default: true,
    });
    expect(edited.blocks[0].outgoing?.at(-1)).toMatchObject({
      condition: "ready",
      default: true,
      from: "start",
      to: "service",
    });
    const selfLoop = connectBlocks(edited, "start", "start", "self");
    expect(selfLoop.blocks[0].outgoing?.at(-1)).toMatchObject({
      id: "self",
      from: "start",
      to: "start",
    });
    expect(connectBlocks(edited, "missing", "service", "missing")).toBe(edited);
    expect(connectBlocks(edited, "start", "service", "new-route")).toBe(edited);

    const moved = updateBlockPosition(edited, "service", { x: 500, y: 240 });
    expect(
      moved.blocks.find((block) => block.id === "service")?.position,
    ).toEqual({ x: 500, y: 240, width: 184, height: 82 });
    const deletedRoute = deleteEdge(moved, "new-route");
    expect(
      deletedRoute.blocks[0].outgoing?.some((edge) => edge.id === "new-route"),
    ).toBe(false);
    const removed = deleteBlock(edited, "service");
    expect(removed.blocks.some((block) => block.id === "service")).toBe(false);
    expect(
      removed.blocks[0].outgoing?.some((edge) => edge.to === "service"),
    ).toBe(false);
    expect(removed.blocks.find((block) => block.id === "end")).toBeDefined();
    expect(deleteBlock(base, "start")).toBe(base);
  });

  it("keeps scope/interrupt references consistent when a contained block is deleted", () => {
    const graph = parseModelerDefinition(
      JSON.stringify({
        ...createBlankDefinition(),
        scopes: [
          {
            id: "scope",
            blocks: ["child", "other"],
            interrupts: [{ target: "child" }, { target: "other" }],
          },
        ],
        blocks: [
          ...createBlankDefinition().blocks,
          { id: "child", kind: "service", title: "Child", parentId: "scope" },
        ],
      }),
    );
    const result = deleteBlock(graph, "child");
    expect(result.scopes?.[0]).toMatchObject({
      blocks: ["other"],
      interrupts: [{ target: "other" }],
    });
  });

  it("deletes a subprocess subtree and refuses to remove a scope start", () => {
    const graph = parseModelerDefinition(
      JSON.stringify({
        ...createBlankDefinition(),
        blocks: [
          ...createBlankDefinition().blocks,
          {
            id: "proc",
            kind: "subprocess",
            title: "Process",
            childStart: "child-start",
            outgoing: [{ id: "to-child", from: "start", to: "proc" }],
          },
          {
            id: "child-start",
            kind: "start",
            title: "Child start",
            parentId: "proc",
            outgoing: [
              { id: "child-route", from: "child-start", to: "child-end" },
            ],
          },
          {
            id: "child-end",
            kind: "end",
            title: "Child end",
            parentId: "proc",
          },
        ],
      }),
    );
    expect(deleteBlock(graph, "child-start")).toBe(graph);
    const result = deleteBlock(graph, "proc");
    expect(result.blocks.map((block) => block.id)).toEqual(["start", "end"]);
    expect(result.blocks[0].outgoing).toMatchObject([
      { id: "start-to-end", to: "end" },
    ]);
  });
});
