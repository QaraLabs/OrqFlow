import { describe, expect, it } from "vitest";

import {
  BLOCK_STATUSES,
  EXECUTION_STATUSES,
  LIVE_BLOCK_STATUSES,
  LIVE_EXECUTION_STATUSES,
  REQUEST_STATUSES,
  TERMINAL_REQUEST_STATUSES,
} from "./status";

describe("backend status fixtures", () => {
  it("matches request statuses emitted by the backend", () => {
    expect(REQUEST_STATUSES).toEqual([
      "active",
      "completed",
      "cancelled",
      "failed",
      "incident_restartable",
    ]);
    expect(TERMINAL_REQUEST_STATUSES).toEqual([
      "completed",
      "cancelled",
      "failed",
    ]);
  });

  it("does not include a frontend-only running status", () => {
    expect(EXECUTION_STATUSES).toEqual([
      "active",
      "waiting",
      "completed",
      "incident",
      "cancelled",
      "killed",
    ]);
    expect(BLOCK_STATUSES).toEqual([
      "active",
      "waiting",
      "completed",
      "cancelled",
    ]);
    expect(LIVE_EXECUTION_STATUSES).toEqual(["active", "waiting"]);
    expect(LIVE_BLOCK_STATUSES).toEqual(["active", "waiting"]);
  });
});
