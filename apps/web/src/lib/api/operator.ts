import { queryOptions } from "@tanstack/react-query";

import type {
  BlockStatus,
  ExecutionStatus,
  RequestStatus,
} from "@/routes/-components/status";
import { api } from "./client";

type ValidationIssueResponse = {
  type: string;
  path: string;
  value?: string;
  message: string;
  fix: string;
};

type RequestEventResponse = {
  eventId: string;
  executionId?: string;
  type: string;
  message: string;
  payload?: Record<string, unknown>;
  correlationId?: string;
  occurredAt: string;
};

type ExecutionResponse = {
  executionId: string;
  parentExecutionId?: string;
  blockId: string;
  status: ExecutionStatus;
  waitingTopic?: string;
  wakeUpAt?: string;
  attempts?: number;
  updatedAt: string;
  startedAt: string;
};

type BlockStateResponse = {
  blockId: string;
  status: BlockStatus;
  executionId?: string;
  activatedAt?: string;
  completedAt?: string;
  wakeUpAt?: string;
  lastError?: string;
  waitingTopic?: string;
};

type RequestResponse = {
  requestId: string;
  workflowCommitHash: string;
  status: RequestStatus;
  createdAt: string;
  updatedAt: string;
  revision: number;
  context: Record<string, unknown>;
  blocks: Record<string, BlockStateResponse>;
  activeExecutions: ExecutionResponse[];
  incident?: {
    executionId: string;
    blockId: string;
    reason: string;
    createdAt: string;
  };
  events?: RequestEventResponse[];
};

type WorkflowBlockResponse = {
  id: string;
  title: string;
  kind: string;
  description?: string;
  deprecated?: string;
  outgoing?: WorkflowEdgeResponse[];
  topic?: string;
  duration?: string;
  retry?: {
    maxAttempts: number;
    backoff?: string;
  };
  color?: "white" | "black" | "blue" | "green" | "amber" | "purple";
  gateway?: {
    mode?: string;
  };
  layout?: {
    x: number;
    y: number;
  };
};

type WorkflowEdgeResponse = {
  id: string;
  from: string;
  to: string;
  label?: string;
  condition?: string;
  default?: boolean;
  annotation?: string;
  loopRole?: "repeat" | "exit";
  layout?: {
    annotationX?: number;
    annotationY?: number;
  };
};

type WorkflowDocResponse = {
  name: string;
  description?: string;
  entry?: {
    description?: string;
    example?: Record<string, unknown>;
    schema?: Record<string, unknown>;
  };
  blocks: WorkflowBlockResponse[];
};

type RuntimeSummaryResponse = {
  system: {
    now: string;
  };
  activeRequests: number;
  completedRequests: number;
  incidentRequests: number;
  operatorCreateRequestsEnabled?: boolean;
  workflowDefinition: WorkflowDocResponse;
  workflowStatus: {
    healthy: boolean;
    commitHash?: string;
    shortCommitHash?: string;
    sourceRef?: string;
    sourceGraphHash?: string;
    lastError?: string;
    contractUpdatedAt?: string;
    validationIssues?: ValidationIssueResponse[];
  };
  recentEvents: RequestEventResponse[];
};

type RequestsPageResponse = {
  items: RequestResponse[];
  total: number;
  page: number;
  pageSize: number;
};

type RequestOptions = {
  signal?: AbortSignal;
};

type RequestTab = "active" | "incidents" | "history";

export const REQUEST_PAGE_SIZE = 30;
export const RUNTIME_REFETCH_INTERVAL_MS = 2000;

async function fetchRuntimeSummary(options: RequestOptions) {
  const response = await api.get("/api/v1/operator/runtime", options);
  return response.data as RuntimeSummaryResponse;
}

async function fetchRequests(options: RequestOptions) {
  const response = await api.get("/api/v1/operator/requests", options);
  return response.data as RequestResponse[];
}

async function fetchRequestsPage(
  input: {
    tab: RequestTab;
    workflowCommitHash: string;
    requestSearch: string;
    executionSearch: string;
    page: number;
    pageSize?: number;
  },
  options: RequestOptions,
) {
  const response = await api.get("/api/v1/operator/requests/search", {
    ...options,
    params: {
      tab: input.tab,
      workflowCommitHash: input.workflowCommitHash,
      requestSearch: input.requestSearch,
      executionSearch: input.executionSearch,
      page: input.page,
      pageSize: input.pageSize ?? REQUEST_PAGE_SIZE,
    },
  });
  return response.data as RequestsPageResponse;
}

async function fetchRequestDetails(requestId: string, options: RequestOptions) {
  const response = await api.get(`/api/v1/requests/${requestId}`, options);
  return response.data as RequestResponse;
}

export async function postOperatorAction(input: { requestId: string; payload: unknown }) {
  const response = await api.post(
    `/api/v1/operator/requests/${input.requestId}/actions`,
    input.payload,
  );
  return response.data as unknown;
}

export async function postRequestMessage(input: {
  requestId: string;
  executionId: string;
  topic: string;
}) {
  const response = await api.post(
    `/api/v1/requests/${input.requestId}/executions/${input.executionId}/messages/${input.topic}`,
    {
      payload: {
        approved_by: "operator",
        comment: "Approved from OrqFlow Operator",
        received_at: new Date().toISOString(),
      },
    },
  );
  return response.data as unknown;
}

export async function createOperatorRequest(payload: unknown) {
  const response = await api.post("/api/v1/operator/requests", payload);
  return response.data as RequestResponse;
}

export const runtimeQueryOptions = () =>
  queryOptions({
    queryKey: ["runtime"],
    queryFn: ({ signal }) => fetchRuntimeSummary({ signal }),
    refetchInterval: RUNTIME_REFETCH_INTERVAL_MS,
  });

export const requestsQueryOptions = () =>
  queryOptions({
    queryKey: ["requests"],
    queryFn: ({ signal }) => fetchRequests({ signal }),
    refetchInterval: RUNTIME_REFETCH_INTERVAL_MS,
  });

export const requestsPageQueryOptions = (input: {
  tab: RequestTab;
  workflowCommitHash: string;
  requestSearch: string;
  executionSearch: string;
  page: number;
  pageSize?: number;
}) =>
  queryOptions({
    queryKey: [
      "requests-page",
      input.tab,
      input.requestSearch,
      input.executionSearch,
      input.workflowCommitHash,
      input.page,
    ],
    queryFn: ({ signal }) => fetchRequestsPage(input, { signal }),
    refetchInterval: RUNTIME_REFETCH_INTERVAL_MS,
  });

export const requestDetailsQueryOptions = (requestId: string) =>
  queryOptions({
    queryKey: ["request", requestId],
    queryFn: ({ signal }) => fetchRequestDetails(requestId, { signal }),
    enabled: Boolean(requestId),
    refetchInterval: RUNTIME_REFETCH_INTERVAL_MS,
  });
