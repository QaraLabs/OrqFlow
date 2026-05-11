import { describe, expect, it, vi } from "vitest";

import { invalidateOperatorQueries } from "./operator-queries";

describe("operator query invalidation", () => {
  it("invalidates list, page, runtime, and active detail queries", async () => {
    const invalidateQueries = vi.fn().mockResolvedValue(undefined);

    await invalidateOperatorQueries({ invalidateQueries }, "req_123");

    expect(invalidateQueries.mock.calls.map(([arg]) => arg.queryKey)).toEqual([
      ["requests"],
      ["requests-page"],
      ["runtime"],
      ["request", "req_123"],
    ]);
  });

  it("skips detail invalidation when no detail request is active", async () => {
    const invalidateQueries = vi.fn().mockResolvedValue(undefined);

    await invalidateOperatorQueries({ invalidateQueries }, "");

    expect(invalidateQueries.mock.calls.map(([arg]) => arg.queryKey)).toEqual([
      ["requests"],
      ["requests-page"],
      ["runtime"],
    ]);
  });
});
