import { describe, expect, it } from "vitest";

import type { Execution, RequestEvent } from "./types";

import {
  executionDepth,
  filterEvents,
  overviewTokens,
  parseMapping,
} from "./operations-state";

describe("operator state independent of recent request samples", () => {
  it("retains aggregate cardinality without generating a token per request", () => {
    expect(overviewTokens()).toEqual([]);
    const tokens = overviewTokens({
      counts: { active: 402, incidents: 2, history: 999 },
      snapshots: [],
      activity: [
        { blockId: "old-wait", active: 300, waiting: 100, incidents: 2 },
        { blockId: "idle", active: 0, waiting: 0, incidents: 0 },
      ],
    });
    expect(tokens).toHaveLength(3);
    expect(tokens.reduce((sum, token) => sum + (token.count ?? 1), 0)).toBe(
      402,
    );
    expect(tokens.at(-1)?.tone).toBe("incident");
    expect(tokens.every((token) => token.blockId === "old-wait")).toBe(true);
  });
  it("walks scopes without looping through malformed parent cycles", () => {
    const root = { executionId: "root" } as Execution;
    const child = {
      executionId: "child",
      parentExecutionId: "root",
    } as Execution;
    const leaf = {
      executionId: "leaf",
      parentExecutionId: "child",
    } as Execution;
    expect(executionDepth(root, [root, child, leaf])).toBe(0);
    expect(executionDepth(leaf, [root, child, leaf])).toBe(2);
    expect(executionDepth(leaf, [])).toBe(0);
    expect(
      executionDepth(child, [child, { ...root, parentExecutionId: "child" }]),
    ).toBe(1);
  });
  it("filters events by execution and text without conflating branches", () => {
    const events = [
      { eventId: "one", executionId: "a", type: "route", message: "Approved" },
      { eventId: "two", executionId: "b", type: "failed", message: "Declined" },
      { eventId: "three", type: "variables_updated", message: "Changed" },
    ] as RequestEvent[];
    expect(filterEvents(events, "", "")).toEqual(events);
    expect(
      filterEvents(events, "a", " APPROVED ").map((event) => event.eventId),
    ).toEqual(["one"]);
    expect(filterEvents(events, "a", "Declined")).toEqual([]);
    expect(
      filterEvents(events, "", "variables").map((event) => event.eventId),
    ).toEqual(["three"]);
  });
  it("accepts explicit mappings and rejects ambiguous input shapes", () => {
    expect(parseMapping("{}")).toEqual({});
    expect(parseMapping('{"review":"review-v2"}')).toEqual({
      review: "review-v2",
    });
    for (const value of [
      "null",
      "[]",
      '"a"',
      "1",
      "true",
      "{",
      '{"a":1}',
      '{"a":" "}',
      '{" ":"b"}',
    ])
      expect(() => parseMapping(value)).toThrow();
  });
});
