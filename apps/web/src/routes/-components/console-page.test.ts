import { describe, expect, it } from "vitest";

import type { Request, RuntimeSummary } from "./types";

import {
  buildFlowTokens,
  buildRequestCountsForWorkflowCommit,
  buildWorkflowCommitOptions,
  formatDateTime,
  shortCommitHash,
  shouldLoadWorkflowCommit,
  workflowForSelectedCommit,
} from "./operator-state";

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

  it("ignores stale active block state on terminal requests", () => {
    expect(
      buildFlowTokens([
        {
          ...baseRequest,
          status: "cancelled",
          blocks: {
            start: {
              blockId: "start",
              status: "active",
            },
          },
          activeExecutions: [
            {
              executionId: "exec_cancelled",
              blockId: "start",
              status: "cancelled",
              startedAt: "2026-05-08T00:00:00Z",
              updatedAt: "2026-05-08T00:02:00Z",
            },
          ],
        },
      ]),
    ).toEqual([]);
  });

  it("keeps timer wake-up metadata on live tokens", () => {
    expect(
      buildFlowTokens([
        {
          ...baseRequest,
          activeExecutions: [
            {
              executionId: "exec_timer",
              blockId: "approval-timer",
              status: "waiting",
              wakeUpAt: "2026-05-08T00:03:00Z",
              attempts: 1,
              startedAt: "2026-05-08T00:00:00Z",
              updatedAt: "2026-05-08T00:02:00Z",
            },
          ],
        },
      ]),
    ).toEqual([
      expect.objectContaining({
        blockId: "approval-timer",
        wakeUpAt: "2026-05-08T00:03:00Z",
        attempts: 1,
      }),
    ]);
  });

  it("does not treat unowned running status as live", () => {
    expect(
      buildFlowTokens([
        {
          ...baseRequest,
          blocks: {
            service: {
              blockId: "service",
              status: "running" as never,
            },
          },
          activeExecutions: [],
        },
      ]),
    ).toEqual([]);
  });

  it("sorts workflow commits by deployment time with the latest first", () => {
    const runtime = {
      system: {
        now: "2026-05-08T00:05:00Z",
      },
      workflowStatus: {
        healthy: true,
        commitHash: "def678901234",
        contractUpdatedAt: "2026-05-08T00:03:00Z",
      },
      deployments: [
        {
          deploymentId: "dep-1",
          status: "active",
          commitHash: "abc123456789",
          snapshotCommitHash: "abc123456789",
          createdAt: "2026-05-08T00:01:00Z",
        },
        {
          deploymentId: "dep-2",
          status: "active",
          commitHash: "def678901234",
          snapshotCommitHash: "def678901234",
          createdAt: "2026-05-08T00:03:00Z",
        },
      ],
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

  it("uses runtime workflow commit summaries for options and counts", () => {
    const runtime = {
      system: {
        now: "2026-05-08T00:05:00Z",
      },
      workflowStatus: {
        healthy: true,
        commitHash: "active123456",
      },
      workflowCommits: [
        {
          commitHash: "older123456",
          latestRequestAt: "2026-05-08T00:04:00Z",
          activeRequests: 4,
          completedRequests: 120,
          incidentRequests: 2,
          totalRequests: 124,
        },
      ],
    } as RuntimeSummary;

    expect(buildWorkflowCommitOptions([], runtime)).toContain("older123456");
    expect(
      buildRequestCountsForWorkflowCommit([], runtime, "older123456"),
    ).toEqual({
      active: 4,
      incidents: 2,
      history: 120,
    });
  });

  it("uses the selected workflow definition for older commits", () => {
    const activeWorkflow = { name: "CurrentFlow", blocks: [] };
    const selectedWorkflow = { name: "OldFlow", blocks: [] };

    expect(shouldLoadWorkflowCommit("old123456789", "new123456789")).toBe(true);
    expect(
      workflowForSelectedCommit({
        activeWorkflow,
        selectedWorkflow,
        selectedCommitHash: "old123456789",
        activeCommitHash: "new123456789",
      }),
    ).toBe(selectedWorkflow);
    expect(
      workflowForSelectedCommit({
        activeWorkflow,
        selectedWorkflow,
        selectedCommitHash: "new123456789",
        activeCommitHash: "new123456789",
      }),
    ).toBe(activeWorkflow);
    expect(
      workflowForSelectedCommit({
        activeWorkflow,
        selectedCommitHash: "old123456789",
        activeCommitHash: "new123456789",
      }),
    ).toBeUndefined();
  });

  it("shortens graph commit hashes with the graph prefix preserved", () => {
    expect(
      shortCommitHash(
        "graph:21d8fa882e518ac8148fdacaaac6027b6dc6a6259b37e0604f4d9266526ba29a",
      ),
    ).toBe("graph:21d8fa88");
  });

  it("formats timestamps in en-GB 24-hour format", () => {
    expect(formatDateTime("2026-05-08T13:04:05Z")).toMatch(
      /^08\/05\/2026, \d{2}:\d{2}:\d{2}$/,
    );
  });
});
