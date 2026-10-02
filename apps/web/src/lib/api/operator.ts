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
  workflowId: string;
  workflowSnapshotId?: string;
  workflowCommitHash: string;
  workflowShortCommitHash?: string;
  workflowSourceRef?: string;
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
  parentId?: string;
  childStart?: string;
  sourceKind?: string;
  position?: { x: number; y: number; width: number; height: number };
  inputMappings?: Array<{ name: string; expression?: string; value?: unknown }>;
  outputMappings?: Array<{
    name: string;
    expression?: string;
    value?: unknown;
  }>;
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
  loopRole?: "again" | "repeat" | "exit" | "wait" | "time" | "join";
  delay?: string;
  layout?: {
    annotationX?: number;
    annotationY?: number;
  };
};

type WorkflowDocResponse = {
  schemaVersion?: string;
  semantics?: string;
  name: string;
  description?: string;
  entry?: {
    description?: string;
    example?: Record<string, unknown>;
    schema?: Record<string, unknown>;
  };
  blocks: WorkflowBlockResponse[];
  scopes?: Array<{
    id: string;
    blocks: string[];
    interrupts: Array<{
      id: string;
      target: string;
      duration?: string;
      condition?: string;
    }>;
  }>;
};

type WorkflowSnapshotResponse = {
  snapshotId: string;
  commitHash: string;
  shortCommitHash?: string;
  sourceRef?: string;
  sourceGraphHash?: string;
  revision: number;
  lifecycle: string;
  definition: WorkflowDocResponse;
  sourceContract?: string;
  publishedAt: string;
  lastContractUpdatedAt?: string;
  validationIssues?: ValidationIssueResponse[];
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
  jobs: ["jobs"] as const,
  workflows: ["workflows"] as const,
  requests: ["requests"] as const,
  requestsPage: ["requests-page"] as const,
  request: (requestId: string) => ["request", requestId] as const,
};

async function fetchWorkflows(options: RequestOptions) {
  const response = await api.get("/api/v1/workflows", options);
  return response.data as WorkflowSnapshotResponse[];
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
    workflowId: string;
    requestSearch: string;
    page: number;
    pageSize?: number;
  },
  options: RequestOptions,
) {
  const response = await api.get("/api/v1/operator/requests/search", {
    ...options,
    params: {
      tab: input.tab,
      workflowId: input.workflowId,
      requestSearch: input.requestSearch,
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

async function postWorkflowRequest(input: {
  workflowId: string;
  payload: Record<string, unknown>;
  businessKey?: string;
}) {
  const response = await api.post(
    `/api/v1/workflows/${encodeURIComponent(input.workflowId)}/requests`,
    input.payload,
    input.businessKey
      ? { headers: { "X-OrqFlow-Business-Key": input.businessKey } }
      : undefined,
  );
  return response.data;
}

async function postRequestMessage(input: {
  requestId: string;
  executionId: string;
  topic: string;
  payload: Record<string, unknown>;
}) {
  const response = await api.post(
    `/api/v1/requests/${encodeURIComponent(input.requestId)}/executions/${encodeURIComponent(input.executionId)}/messages/${encodeURIComponent(input.topic)}`,
    { payload: input.payload },
  );
  return response.data;
}

function invalidateOperatorQueries(
  queryClient: QueryClient,
  detailRequestId?: string,
) {
  void queryClient.invalidateQueries({ queryKey: operatorQueryKeys.requests });
  void queryClient.invalidateQueries({
    queryKey: operatorQueryKeys.requestsPage,
  });
  void queryClient.invalidateQueries({ queryKey: operatorQueryKeys.workflows });
  void queryClient.invalidateQueries({ queryKey: operatorQueryKeys.jobs });
  if (detailRequestId) {
    void queryClient.invalidateQueries({
      queryKey: operatorQueryKeys.request(detailRequestId),
    });
  }
}

const workflowsQueryOptions = () =>
  queryOptions({
    queryKey: operatorQueryKeys.workflows,
    queryFn: ({ signal }) => fetchWorkflows({ signal }),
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
  workflowId: string;
  requestSearch: string;
  page: number;
  pageSize?: number;
}) =>
  queryOptions({
    queryKey: [
      ...operatorQueryKeys.requestsPage,
      input.tab,
      input.requestSearch,
      input.workflowId,
      input.page,
    ],
    queryFn: ({ signal }) => fetchRequestsPage(input, { signal }),
    enabled: Boolean(input.workflowId),
    refetchInterval: RUNTIME_REFETCH_INTERVAL_MS,
  });

const requestDetailsQueryOptions = (requestId: string) =>
  queryOptions({
    queryKey: operatorQueryKeys.request(requestId),
    queryFn: ({ signal }) => fetchRequestDetails(requestId, { signal }),
    enabled: Boolean(requestId),
    refetchInterval: RUNTIME_REFETCH_INTERVAL_MS,
  });

export function useWorkflowsQuery() {
  return useQuery(workflowsQueryOptions());
}

export function useRequestsQuery() {
  return useQuery(requestsQueryOptions());
}

export function useJobsQuery() {
  return useQuery(jobsQueryOptions());
}

export function useRequestsPageQuery(input: {
  tab: RequestTab;
  workflowId: string;
  requestSearch: string;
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

export function useStartWorkflowRequestMutation(
  options?: UseMutationOptions<
    unknown,
    Error,
    {
      workflowId: string;
      payload: Record<string, unknown>;
      businessKey?: string;
    }
  >,
) {
  const queryClient = useQueryClient();
  return useMutation({
    ...options,
    mutationFn: postWorkflowRequest,
    onSuccess: (data, variables, onMutateResult, context) => {
      invalidateOperatorQueries(queryClient);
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
