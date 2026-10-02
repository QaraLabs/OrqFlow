import { describe, expect, it } from "vitest";

import type { Request } from "./types";

import {
  buildFlowTokens,
  currentStep,
  formatDateTime,
  shortCommitHash,
  formatJSON,
} from "./operator-state";

const request: Request = {
  requestId: "r1",
  workflowId: "A",
  workflowCommitHash: "local:1234567890",
  status: "active",
  revision: 1,
  createdAt: "",
  updatedAt: "",
  context: {},
  activeExecutions: [],
  blocks: { legacy: { blockId: "legacy", status: "waiting" } },
};
describe("legacy operator state and date presentation", () => {
  it("keeps live legacy block state visible without execution records", () => {
    expect(currentStep(request)).toBe("legacy");
    expect(buildFlowTokens([request])).toEqual([
      {
        requestId: "r1",
        blockId: "legacy",
        status: "waiting",
        tone: "active",
        updatedAt: "",
      },
    ]);
  });
  it("preserves local source identifiers and explains missing or invalid dates", () => {
    expect(shortCommitHash("local:1234567890")).toBe("local:12345678");
    expect(formatDateTime("")).toBe("n/a");
    expect(formatDateTime("not-a-date")).toBe("not-a-date");
    expect(formatJSON({ message: "inspect" })).toBe(
      '{\n  "message": "inspect"\n}',
    );
  });
});
