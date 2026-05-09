import { describe, expect, it } from "vitest";

import { buildFlowTokens, buildWorkflowCommitOptions } from "./console-page";
import type { Request, RuntimeSummary } from "./types";

const baseRequest: Request = {
  requestId: "req_1",
  workflowCommitHash: "abc123456789",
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

  it("sorts workflow commits with the latest first", () => {
    const runtime = {
      workflowStatus: {
        healthy: true,
        commitHash: "def678901234",
      },
    } as RuntimeSummary;

    expect(
      buildWorkflowCommitOptions(
        [
          baseRequest,
          {
            ...baseRequest,
            requestId: "req_2",
            workflowCommitHash: "789abc123456",
          },
        ],
        runtime,
      ),
    ).toEqual(["def678901234", "abc123456789", "789abc123456"]);
  });
});
