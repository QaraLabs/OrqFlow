import type { FlowToken } from "./flow-canvas";
import type {
  Request,
  RequestEvent,
  RuntimeSummary,
  WorkflowCommitSummary,
  WorkflowDoc,
} from "./types";

import {
  isLiveBlockStatus,
  isLiveExecutionStatus,
  isTerminalRequestStatus,
} from "./status";

export type RequestTab = "active" | "incidents" | "history";
export type RequestCounts = Record<RequestTab, number>;

export const WORKFLOW_COMMIT_ALL_FILTER = "all";
export const WORKFLOW_COMMIT_ALL_LABEL = "All commits";

export type RequestsPage = {
  items: Request[];
  total: number;
  page: number;
  pageSize: number;
};

export const REQUEST_PAGE_SIZE = 30;
export const RUNTIME_REFETCH_INTERVAL_MS = 2000;

export function buildFlowTokens(requests: Request[]) {
  return requests.flatMap((request): FlowToken[] => {
    if (isTerminalRequest(request)) {
      return [];
    }
    const tokens: FlowToken[] = [];
    if (request.incident) {
      tokens.push({
        requestId: request.requestId,
        blockId: request.incident.blockId,
        status: request.status,
        tone: "incident",
        updatedAt: request.updatedAt,
      });
    }

    for (const activeExecution of request.activeExecutions.filter((execution) =>
      isLiveExecutionStatus(execution.status),
    )) {
      tokens.push({
        requestId: request.requestId,
        blockId: activeExecution.blockId,
        status: activeExecution.status,
        tone: "active",
        updatedAt: activeExecution.updatedAt,
        wakeUpAt: activeExecution.wakeUpAt,
        attempts: activeExecution.attempts,
      });
    }

    if (tokens.length > 0) {
      return tokens;
    }

    const activeBlock = Object.values(request.blocks).find((block) =>
      isLiveBlockStatus(block.status),
    );
    if (!activeBlock) {
      return [];
    }
    return [
      {
        requestId: request.requestId,
        blockId: activeBlock.blockId,
        status: activeBlock.status,
        tone: "active",
        updatedAt: request.updatedAt,
      },
    ];
  });
}

export function buildRequestCounts(requests: Request[]): RequestCounts {
  return {
    active: requests.filter((request) => !isTerminalRequest(request)).length,
    incidents: requests.filter(isIncidentRequest).length,
    history: requests.filter(isTerminalRequest).length,
  };
}

export function buildRequestCountsForWorkflowCommit(
  requests: Request[],
  runtime: RuntimeSummary | undefined,
  commitHash: string,
): RequestCounts {
  const summaries = runtime?.workflowCommits ?? [];
  if (summaries.length === 0) {
    return buildRequestCounts(
      filterRequestsByWorkflowCommitHash(requests, commitHash),
    );
  }

  const matchingSummaries =
    commitHash === WORKFLOW_COMMIT_ALL_FILTER
      ? summaries
      : summaries.filter((summary) => summary.commitHash === commitHash);

  return matchingSummaries.reduce<RequestCounts>(
    (counts, summary) => ({
      active: counts.active + summary.activeRequests,
      incidents: counts.incidents + summary.incidentRequests,
      history: counts.history + summary.completedRequests,
    }),
    { active: 0, incidents: 0, history: 0 },
  );
}

export function filterRequestsByWorkflowCommitHash(
  requests: Request[],
  commitHash: string,
) {
  if (commitHash === WORKFLOW_COMMIT_ALL_FILTER) {
    return requests;
  }
  return requests.filter(
    (request) => request.workflowCommitHash === commitHash,
  );
}

export function buildWorkflowCommitOptions(
  requests: Request[],
  runtime?: RuntimeSummary,
) {
  const commits = new Map<string, string>();
  for (const summary of runtime?.workflowCommits ?? []) {
    addWorkflowCommitSummary(commits, summary);
  }
  for (const deployment of runtime?.deployments ?? []) {
    if (deployment.commitHash && !commits.has(deployment.commitHash)) {
      commits.set(deployment.commitHash, deployment.createdAt);
    }
  }
  for (const request of requests) {
    if (
      request.workflowCommitHash &&
      !commits.has(request.workflowCommitHash)
    ) {
      commits.set(request.workflowCommitHash, request.createdAt);
    }
  }
  if (
    runtime?.workflowStatus.commitHash &&
    !commits.has(runtime.workflowStatus.commitHash)
  ) {
    const deployedAt =
      runtime.workflowStatus.contractUpdatedAt ?? runtime.system.now;
    commits.set(runtime.workflowStatus.commitHash, deployedAt);
  }
  return [...commits.entries()]
    .sort((left, right) => right[1].localeCompare(left[1]))
    .map(([commitHash]) => commitHash);
}

function addWorkflowCommitSummary(
  commits: Map<string, string>,
  summary: WorkflowCommitSummary,
) {
  if (summary.commitHash && !commits.has(summary.commitHash)) {
    commits.set(summary.commitHash, summary.latestRequestAt);
  }
}

export function shouldLoadWorkflowCommit(
  selectedCommitHash: string,
  activeCommitHash?: string,
) {
  return (
    selectedCommitHash !== WORKFLOW_COMMIT_ALL_FILTER &&
    Boolean(selectedCommitHash) &&
    selectedCommitHash !== activeCommitHash
  );
}

export function workflowForSelectedCommit(input: {
  activeWorkflow?: WorkflowDoc;
  selectedWorkflow?: WorkflowDoc;
  selectedCommitHash: string;
  activeCommitHash?: string;
}) {
  return shouldLoadWorkflowCommit(
    input.selectedCommitHash,
    input.activeCommitHash,
  )
    ? input.selectedWorkflow
    : input.activeWorkflow;
}

export function displayWorkflowVersion(
  request: Pick<Request, "workflowCommitHash" | "workflowShortCommitHash">,
) {
  return (
    request.workflowShortCommitHash ||
    shortCommitHash(request.workflowCommitHash)
  );
}

export function shortCommitHash(commitHash: string) {
  if (commitHash === WORKFLOW_COMMIT_ALL_FILTER) {
    return WORKFLOW_COMMIT_ALL_LABEL;
  }
  if (commitHash.startsWith("local:")) {
    return commitHash.slice(0, "local:".length + 8);
  }
  if (commitHash.startsWith("graph:")) {
    return commitHash.slice(0, "graph:".length + 8);
  }
  return commitHash.slice(0, 8);
}

export function formatWorkflowCommitOption(commitHash: string) {
  return commitHash === WORKFLOW_COMMIT_ALL_FILTER
    ? WORKFLOW_COMMIT_ALL_LABEL
    : shortCommitHash(commitHash);
}

export function recentEvents(events: RequestEvent[], limit: number) {
  return [...events]
    .sort((left, right) => right.occurredAt.localeCompare(left.occurredAt))
    .slice(0, limit);
}

export function shortId(value: string) {
  return value.length > 8 ? value.slice(0, 8) : value;
}

export function describeRequestState(
  request: Request,
  step: string,
  key: string,
) {
  if (request.incident) {
    return `Customer ${key} is paused at ${step}. Fix the incident, then restart the request.`;
  }
  if (isTerminalRequest(request)) {
    return `Customer ${key} has finished the workflow. The request is now in history.`;
  }
  return `Customer ${key} is moving through the workflow at ${step}.`;
}

export function friendlyEventTitle(type: string) {
  return type
    .replace(/[_-]+/g, " ")
    .replace(/\b\w/g, (letter) => letter.toUpperCase());
}

export function currentStep(request: Request) {
  if (request.incident) {
    return request.incident.blockId;
  }
  if (request.activeExecutions.length > 0) {
    return request.activeExecutions
      .map((execution) => execution.blockId)
      .join(", ");
  }
  const activeBlock = Object.values(request.blocks).find((block) =>
    isLiveBlockStatus(block.status),
  );
  if (activeBlock) {
    return activeBlock.blockId;
  }
  if (isTerminalRequest(request)) {
    return "finished";
  }
  return "pending";
}

export function businessKey(request: Request) {
  const value =
    request.context.customer_id ??
    request.context.business_key ??
    request.context.order_id ??
    request.context.id;
  return typeof value === "string" || typeof value === "number"
    ? String(value)
    : "n/a";
}

export function isIncidentRequest(request: Request) {
  return Boolean(request.incident) || request.status.startsWith("incident");
}

export function isTerminalRequest(request: Request) {
  return isTerminalRequestStatus(request.status);
}

export function formatDateTime(value: string) {
  if (!value) {
    return "n/a";
  }
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return value;
  }
  return date.toLocaleString("en-GB", {
    year: "numeric",
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
    hour12: false,
  });
}

export function formatJSON(value: unknown) {
  return JSON.stringify(value, null, 2);
}
