import { describe, expect, it } from "vitest";

import type { Request, WorkflowSnapshot } from "./types";

import {
  buildFlowTokens,
  buildRequestCountsForWorkflowId,
  buildWorkflowOptions,
  businessKey,
  currentStep,
  formatDateTime,
  shortCommitHash,
  workflowForSelectedId,
} from "./operator-state";

const baseRequest: Request = {
  requestId: "req_1",
  workflowId: "ApprovalFlow",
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
  it("uses the persisted business key", () => {
    expect(businessKey({ ...baseRequest, businessKey: "application-1" })).toBe(
      "application-1",
    );
  });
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

  it("does not show scope interrupt watchers as workflow tokens", () => {
    const request: Request = {
      ...baseRequest,
      activeExecutions: [
        {
          executionId: "exec_wait",
          blockId: "review",
          status: "waiting",
          waitingTopic: "decision",
          startedAt: "2026-05-08T00:00:00Z",
          updatedAt: "2026-05-08T00:02:00Z",
        },
        {
          executionId: "exec_timer",
          blockId: "review",
          status: "waiting",
          scopeId: "approval",
          scopeInterruptId: "approval-timeout",
          startedAt: "2026-05-08T00:00:00Z",
          updatedAt: "2026-05-08T00:02:00Z",
        },
      ],
    };

    expect(buildFlowTokens([request])).toHaveLength(1);
    expect(currentStep(request)).toBe("review");
  });

  it("shows terminal requests as finished despite cancelled executions", () => {
    expect(
      currentStep({
        ...baseRequest,
        status: "cancelled",
        activeExecutions: [
          {
            executionId: "exec_cancelled",
            blockId: "review",
            status: "cancelled",
            startedAt: "2026-05-08T00:00:00Z",
            updatedAt: "2026-05-08T00:02:00Z",
          },
        ],
      }),
    ).toBe("finished");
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

  it("builds sorted workflow options from active workflow snapshots", () => {
    const workflows = [
      workflowSnapshot("BillingFlow"),
      workflowSnapshot("ApprovalFlow"),
    ];

    expect(buildWorkflowOptions(workflows)).toEqual([
      { workflowId: "ApprovalFlow", label: "ApprovalFlow" },
      { workflowId: "BillingFlow", label: "BillingFlow" },
    ]);
  });

  it("filters counts by workflow id", () => {
    expect(
      buildRequestCountsForWorkflowId(
        [
          {
            ...baseRequest,
            status: "active",
          },
          {
            ...baseRequest,
            requestId: "req_2",
            status: "completed",
          },
          {
            ...baseRequest,
            requestId: "req_3",
            workflowId: "BillingFlow",
            status: "active",
          },
        ],
        "ApprovalFlow",
      ),
    ).toEqual({
      active: 1,
      incidents: 0,
      history: 1,
    });
  });

  it("uses the selected workflow definition by workflow id", () => {
    const workflows = [workflowSnapshot("OldFlow")];
    expect(
      workflowForSelectedId({
        workflows,
        selectedWorkflowId: "OldFlow",
      }),
    ).toBe(workflows[0].definition);
    expect(
      workflowForSelectedId({
        workflows,
        selectedWorkflowId: "MissingFlow",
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

function workflowSnapshot(name: string): WorkflowSnapshot {
  return {
    snapshotId: `${name}-snapshot`,
    commitHash: `${name}-commit`,
    revision: 1,
    lifecycle: "active",
    definition: { name, blocks: [] },
    publishedAt: "2026-05-08T00:00:00Z",
  };
}
