import type { FlowToken } from "./flow-canvas";
import type { Request, RequestEvent, WorkflowSnapshot } from "./types";

import {
  isLiveBlockStatus,
  isLiveExecutionStatus,
  isTerminalRequestStatus,
} from "./status";

export type RequestTab = "active" | "incidents" | "history";
export type RequestCounts = Record<RequestTab, number>;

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
        executionId: request.incident.executionId,
        blockId: request.incident.blockId,
        status: request.status,
        tone: "incident",
        updatedAt: request.updatedAt,
      });
    }

    for (const activeExecution of request.activeExecutions.filter(
      (execution) =>
        !execution.scopeInterruptId && isLiveExecutionStatus(execution.status),
    )) {
      tokens.push({
        requestId: request.requestId,
        executionId: activeExecution.executionId,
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

export type WorkflowOption = {
  workflowId: string;
  label: string;
};

export function buildRequestCountsForWorkflowId(
  requests: Request[],
  workflowId: string,
): RequestCounts {
  return buildRequestCounts(filterRequestsByWorkflowId(requests, workflowId));
}

export function filterRequestsByWorkflowId(
  requests: Request[],
  workflowId: string,
) {
  if (!workflowId) {
    return [];
  }
  return requests.filter((request) => request.workflowId === workflowId);
}

export function buildWorkflowOptions(
  workflows: WorkflowSnapshot[],
): WorkflowOption[] {
  const options = new Map<string, WorkflowOption>();
  for (const workflow of workflows) {
    const workflowId = workflow.definition.name;
    if (workflowId) {
      options.set(workflowId, {
        workflowId,
        label: workflowId,
      });
    }
  }
  return [...options.values()].sort((left, right) =>
    left.label.localeCompare(right.label),
  );
}

export function workflowForSelectedId(input: {
  workflows: WorkflowSnapshot[];
  selectedWorkflowId: string;
}) {
  const selectedWorkflow = input.workflows.find(
    (workflow) => workflow.definition.name === input.selectedWorkflowId,
  );
  return selectedWorkflow?.definition;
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
  if (commitHash.startsWith("local:")) {
    return commitHash.slice(0, "local:".length + 8);
  }
  if (commitHash.startsWith("graph:")) {
    return commitHash.slice(0, "graph:".length + 8);
  }
  return commitHash.slice(0, 8);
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
  const currentExecutions = request.activeExecutions.filter(
    (execution) =>
      !execution.scopeInterruptId && isLiveExecutionStatus(execution.status),
  );
  if (currentExecutions.length > 0) {
    return currentExecutions.map((execution) => execution.blockId).join(", ");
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
    request.businessKey ??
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
