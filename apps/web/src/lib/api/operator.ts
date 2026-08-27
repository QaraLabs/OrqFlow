import type { QueryClient, UseMutationOptions } from "@tanstack/react-query";

import {
  queryOptions,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";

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
  backend?: string;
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
  loopRole?: "again" | "repeat" | "exit" | "wait" | "time" | "join";
  delay?: string;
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
  deployments?: Array<{
    deploymentId: string;
    status: string;
    snapshotId?: string;
    commitHash: string;
    shortCommitHash?: string;
    sourceRef?: string;
    workflowPath?: string;
    snapshotCommitHash: string;
    createdAt: string;
  }>;
  workflowCommits?: Array<{
    commitHash: string;
    shortCommitHash?: string;
    sourceRef?: string;
    latestRequestAt: string;
    activeRequests: number;
    completedRequests: number;
    incidentRequests: number;
    totalRequests: number;
  }>;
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

type ServiceJobResponse = {
  idempotencyKey: string;
  requestId: string;
  executionId: string;
  blockId: string;
  topic: string;
  status: "available" | "leased" | "completed" | "failed";
  workerId?: string;
  leaseExpiresAt?: string;
  attempt: number;
  availableAt: string;
  createdAt: string;
  updatedAt: string;
};

type RequestOptions = {
  signal?: AbortSignal;
};

type RequestTab = "active" | "incidents" | "history";

export const REQUEST_PAGE_SIZE = 30;
export const RUNTIME_REFETCH_INTERVAL_MS = 2000;

const operatorQueryKeys = {
  runtime: ["runtime"] as const,
  jobs: ["jobs"] as const,
  workflow: (commitHash: string) => ["workflow", commitHash] as const,
  requests: ["requests"] as const,
  requestsPage: ["requests-page"] as const,
  request: (requestId: string) => ["request", requestId] as const,
};

async function fetchRuntimeSummary(options: RequestOptions) {
  const response = await api.get("/api/v1/operator/runtime", options);
  return response.data as RuntimeSummaryResponse;
}

async function fetchWorkflowDefinition(
  commitHash: string,
  options: RequestOptions,
) {
  const response = await api.get("/api/v1/workflow", {
    ...options,
    params: { commitHash },
  });
  return (response.data as { definition: WorkflowDocResponse }).definition;
}

async function fetchRequests(options: RequestOptions) {
  const response = await api.get("/api/v1/operator/requests", options);
  return response.data as RequestResponse[];
}

async function fetchJobs(options: RequestOptions) {
  const response = await api.get("/api/v1/operator/jobs", {
    ...options,
    params: { pageSize: 100 },
  });
  return response.data as ServiceJobResponse[];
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

async function postOperatorAction(input: {
  requestId: string;
  payload: unknown;
}) {
  const response = await api.post(
    `/api/v1/operator/requests/${input.requestId}/actions`,
    input.payload,
  );
  return response.data;
}

async function postRequestMessage(input: {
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
  return response.data;
}

async function createOperatorRequest(payload: unknown) {
  const response = await api.post("/api/v1/operator/requests", payload);
  return response.data as RequestResponse;
}

function invalidateOperatorQueries(
  queryClient: QueryClient,
  detailRequestId?: string,
) {
  void queryClient.invalidateQueries({ queryKey: operatorQueryKeys.requests });
  void queryClient.invalidateQueries({
    queryKey: operatorQueryKeys.requestsPage,
  });
  void queryClient.invalidateQueries({ queryKey: operatorQueryKeys.jobs });
  void queryClient.invalidateQueries({ queryKey: operatorQueryKeys.runtime });
  if (detailRequestId) {
    void queryClient.invalidateQueries({
      queryKey: operatorQueryKeys.request(detailRequestId),
    });
  }
}

const runtimeQueryOptions = () =>
  queryOptions({
    queryKey: operatorQueryKeys.runtime,
    queryFn: ({ signal }) => fetchRuntimeSummary({ signal }),
    refetchInterval: RUNTIME_REFETCH_INTERVAL_MS,
  });

const workflowQueryOptions = (commitHash: string, enabled: boolean) =>
  queryOptions({
    queryKey: operatorQueryKeys.workflow(commitHash),
    queryFn: ({ signal }) => fetchWorkflowDefinition(commitHash, { signal }),
    enabled,
    refetchInterval: RUNTIME_REFETCH_INTERVAL_MS,
  });

const requestsQueryOptions = () =>
  queryOptions({
    queryKey: operatorQueryKeys.requests,
    queryFn: ({ signal }) => fetchRequests({ signal }),
    refetchInterval: RUNTIME_REFETCH_INTERVAL_MS,
  });

const jobsQueryOptions = () =>
  queryOptions({
    queryKey: operatorQueryKeys.jobs,
    queryFn: ({ signal }) => fetchJobs({ signal }),
    refetchInterval: RUNTIME_REFETCH_INTERVAL_MS,
  });

const requestsPageQueryOptions = (input: {
  tab: RequestTab;
  workflowCommitHash: string;
  requestSearch: string;
  executionSearch: string;
  page: number;
  pageSize?: number;
}) =>
  queryOptions({
    queryKey: [
      ...operatorQueryKeys.requestsPage,
      input.tab,
      input.requestSearch,
      input.executionSearch,
      input.workflowCommitHash,
      input.page,
    ],
    queryFn: ({ signal }) => fetchRequestsPage(input, { signal }),
    refetchInterval: RUNTIME_REFETCH_INTERVAL_MS,
  });

const requestDetailsQueryOptions = (requestId: string) =>
  queryOptions({
    queryKey: operatorQueryKeys.request(requestId),
    queryFn: ({ signal }) => fetchRequestDetails(requestId, { signal }),
    enabled: Boolean(requestId),
    refetchInterval: RUNTIME_REFETCH_INTERVAL_MS,
  });

export function useRuntimeQuery() {
  return useQuery(runtimeQueryOptions());
}

export function useWorkflowQuery(commitHash: string, enabled: boolean) {
  return useQuery(workflowQueryOptions(commitHash, enabled));
}

export function useRequestsQuery() {
  return useQuery(requestsQueryOptions());
}

export function useJobsQuery() {
  return useQuery(jobsQueryOptions());
}

export function useRequestsPageQuery(input: {
  tab: RequestTab;
  workflowCommitHash: string;
  requestSearch: string;
  executionSearch: string;
  page: number;
  pageSize?: number;
}) {
  return useQuery(requestsPageQueryOptions(input));
}

export function useRequestDetailsQuery(requestId: string) {
  return useQuery(requestDetailsQueryOptions(requestId));
}

export function useOperatorActionMutation(
  detailRequestId: string,
  options?: UseMutationOptions<
    unknown,
    Error,
    { requestId: string; payload: unknown }
  >,
) {
  const queryClient = useQueryClient();

  return useMutation({
    ...options,
    mutationFn: postOperatorAction,
    onSuccess: (data, variables, onMutateResult, context) => {
      invalidateOperatorQueries(queryClient, detailRequestId);
      options?.onSuccess?.(data, variables, onMutateResult, context);
    },
  });
}

export function useRequestMessageMutation(
  detailRequestId: string,
  options?: UseMutationOptions<
    unknown,
    Error,
    {
      requestId: string;
      executionId: string;
      topic: string;
    }
  >,
) {
  const queryClient = useQueryClient();

  return useMutation({
    ...options,
    mutationFn: postRequestMessage,
    onSuccess: (data, variables, onMutateResult, context) => {
      invalidateOperatorQueries(queryClient, detailRequestId);
      options?.onSuccess?.(data, variables, onMutateResult, context);
    },
  });
}

export function useCreateOperatorRequestMutation(
  options?: UseMutationOptions<RequestResponse, Error, unknown>,
) {
  const queryClient = useQueryClient();

  return useMutation({
    ...options,
    mutationFn: createOperatorRequest,
    onSuccess: (data, variables, onMutateResult, context) => {
      invalidateOperatorQueries(queryClient, data.requestId);
      options?.onSuccess?.(data, variables, onMutateResult, context);
    },
  });
}
