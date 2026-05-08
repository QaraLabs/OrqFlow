import { describe, expect, it } from "vitest";

import { buildFlowTokens, buildWorkflowVersionOptions } from "./console-page";
import type { Request, RuntimeSummary } from "./types";

const baseRequest: Request = {
  requestId: "req_1",
  workflowVersion: "v1.0.0-r1",
  status: "active",
  createdAt: "2026-05-08T00:00:00Z",
  updatedAt: "2026-05-08T00:02:00Z",
  revision: 1,
  context: {},
  blocks: {},
  activeExecutions: [],
};

describe("operator console helpers", () => {
  it("keeps active and incident tokens visible for the same block", () => {
    const tokens = buildFlowTokens([
      {
        ...baseRequest,
        incident: {
          executionId: "exec_incident",
          blockId: "validate",
          reason: "handler failed",
          createdAt: "2026-05-08T00:01:00Z",
        },
        activeExecutions: [
          {
            executionId: "exec_active",
            blockId: "validate",
            status: "active",
            startedAt: "2026-05-08T00:00:00Z",
            updatedAt: "2026-05-08T00:02:00Z",
          },
        ],
      },
    ]);

    expect(tokens).toEqual([
      expect.objectContaining({
        blockId: "validate",
        requestId: "req_1",
        tone: "incident",
      }),
      expect.objectContaining({
        blockId: "validate",
        requestId: "req_1",
        tone: "active",
      }),
    ]);
  });

  it("sorts workflow versions with the latest first", () => {
    const runtime = {
      watcher: {
        healthy: true,
        effectiveVersion: "v1.2.0-r3",
      },
    } as RuntimeSummary;

    expect(
      buildWorkflowVersionOptions(
        [
          baseRequest,
          { ...baseRequest, requestId: "req_2", workflowVersion: "v1.10.0-r1" },
        ],
        runtime,
      ),
    ).toEqual(["v1.10.0-r1", "v1.2.0-r3", "v1.0.0-r1"]);
  });
});
