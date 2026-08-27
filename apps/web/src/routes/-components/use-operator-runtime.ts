import { useDeferredValue, useEffect, useMemo, useRef, useState } from "react";

import {
  REQUEST_PAGE_SIZE,
  useCreateOperatorRequestMutation,
  useJobsQuery,
  useOperatorActionMutation,
  useRequestDetailsQuery,
  useRequestMessageMutation,
  useRequestsPageQuery,
  useRequestsQuery,
  useRuntimeQuery,
  useWorkflowQuery,
} from "@/lib/api/operator";

import type { Request } from "./types";

import {
  randomPayloadText,
  validatePayloadText,
} from "./create-request-payload";
import {
  buildFlowTokens,
  buildRequestCountsForWorkflowCommit,
  buildWorkflowCommitOptions,
  filterRequestsByWorkflowCommitHash,
  shouldLoadWorkflowCommit,
  WORKFLOW_COMMIT_ALL_FILTER,
  workflowForSelectedCommit,
} from "./operator-state";

const WORKFLOW_COMMIT_HASH_FILTER_STORAGE_KEY =
  "orqflow.operator.workflowCommitHashFilter";

function readStoredWorkflowCommitFilter(): string {
  try {
    return (
      globalThis.localStorage.getItem(
        WORKFLOW_COMMIT_HASH_FILTER_STORAGE_KEY,
      ) ?? ""
    );
  } catch {
    return "";
  }
}

function persistWorkflowCommitFilter(filter: string) {
  try {
    globalThis.localStorage.setItem(
      WORKFLOW_COMMIT_HASH_FILTER_STORAGE_KEY,
      filter,
    );
  } catch {
    // Ignore storage errors in restricted or privacy-sensitive environments.
  }
}

export type SyncErrorNotice = {
  id: string;
  title: string;
  message: string;
};

export function useOperatorRuntime(props: {
  detailRequestId: string;
  isCreateRequestOpen: boolean;
  onRequestCreated: (requestId: string) => void;
}) {
  const [requestFilter, setRequestFilter] = useState("");
  const [executionFilter, setExecutionFilter] = useState("");
  const [requestTab, setRequestTab] = useState<
    "active" | "incidents" | "history"
  >("active");
  const [workflowCommitHashFilter, setWorkflowCommitHashFilter] =
    useState<string>(readStoredWorkflowCommitFilter);
  const [isWorkbenchOpen, setIsWorkbenchOpen] = useState(true);
  const [requestPage, setRequestPage] = useState(1);
  const [createRequestBody, setCreateRequestBody] = useState("{}");
  const [createRequestError, setCreateRequestError] = useState("");
  const requestFilterDeferred = useDeferredValue(requestFilter);
  const executionFilterDeferred = useDeferredValue(executionFilter);

  const runtime = useRuntimeQuery();
  const jobs = useJobsQuery();
  const requests = useRequestsQuery();
  const allRequests = useMemo(() => requests.data ?? [], [requests.data]);
  const commitOptions = useMemo(
    () => buildWorkflowCommitOptions(allRequests, runtime.data),
    [allRequests, runtime.data],
  );
  const activeWorkflowCommitHash = runtime.data?.workflowStatus.commitHash;

  const isCommitFilterInitialized = useRef(false);

  useEffect(() => {
    if (activeWorkflowCommitHash && !isCommitFilterInitialized.current) {
      setWorkflowCommitHashFilter(
        (current) => current || activeWorkflowCommitHash,
      );
      isCommitFilterInitialized.current = true;
    }
  }, [activeWorkflowCommitHash]);

  useEffect(() => {
    if (!workflowCommitHashFilter) {
      return;
    }
    persistWorkflowCommitFilter(workflowCommitHashFilter);
  }, [workflowCommitHashFilter]);

  const effectiveWorkflowCommitHashFilter =
    workflowCommitHashFilter ||
    activeWorkflowCommitHash ||
    commitOptions[0] ||
    "all";
  const shouldFetchSelectedWorkflow = shouldLoadWorkflowCommit(
    effectiveWorkflowCommitHashFilter,
    activeWorkflowCommitHash,
  );
  const selectedWorkflowQuery = useWorkflowQuery(
    effectiveWorkflowCommitHashFilter,
    shouldFetchSelectedWorkflow,
  );
  const pagedRequests = useRequestsPageQuery({
    tab: requestTab,
    workflowCommitHash: effectiveWorkflowCommitHashFilter,
    requestSearch: requestFilterDeferred,
    executionSearch: executionFilterDeferred,
    page: requestPage,
    pageSize: REQUEST_PAGE_SIZE,
  });
  const requestDetails = useRequestDetailsQuery(props.detailRequestId);

  const scopedRequests = useMemo(
    () =>
      filterRequestsByWorkflowCommitHash(
        allRequests,
        effectiveWorkflowCommitHashFilter,
      ),
    [allRequests, effectiveWorkflowCommitHashFilter],
  );
  const activeWorkflow = runtime.data?.workflowDefinition;
  const workflow = workflowForSelectedCommit({
    activeWorkflow,
    selectedWorkflow: selectedWorkflowQuery.data,
    selectedCommitHash: effectiveWorkflowCommitHashFilter,
    activeCommitHash: activeWorkflowCommitHash,
  });
  const entrySchema = activeWorkflow?.entry?.schema;
  const entryExample = activeWorkflow?.entry?.example ?? {};
  const randomRequestExample = useMemo(
    () => randomPayloadText(entrySchema, entryExample),
    [entryExample, entrySchema],
  );
  const detailRequest =
    requestDetails.data ??
    allRequests.find((request) => request.requestId === props.detailRequestId);
  const tokens = useMemo(
    () => buildFlowTokens(scopedRequests),
    [scopedRequests],
  );
  const counts = useMemo(
    () =>
      buildRequestCountsForWorkflowCommit(
        allRequests,
        runtime.data,
        effectiveWorkflowCommitHashFilter,
      ),
    [allRequests, effectiveWorkflowCommitHashFilter, runtime.data],
  );
  const visibleRequests = pagedRequests.data?.items ?? [];
  const createRequestValidation = useMemo(
    () => validatePayloadText(createRequestBody, entrySchema),
    [createRequestBody, entrySchema],
  );
  const syncErrorNotice = useMemo(
    () =>
      buildSyncErrorNotice([
        {
          label: "Runtime",
          error: runtime.error,
          errorUpdatedAt: runtime.errorUpdatedAt,
        },
        {
          label: "Workflow version",
          error: shouldFetchSelectedWorkflow
            ? selectedWorkflowQuery.error
            : null,
          errorUpdatedAt: selectedWorkflowQuery.errorUpdatedAt,
        },
        {
          label: "Jobs",
          error: jobs.error,
          errorUpdatedAt: jobs.errorUpdatedAt,
        },
        {
          label: "Requests",
          error: requests.error,
          errorUpdatedAt: requests.errorUpdatedAt,
        },
        {
          label: "Request page",
          error: pagedRequests.error,
          errorUpdatedAt: pagedRequests.errorUpdatedAt,
        },
        {
          label: "Request details",
          error: props.detailRequestId ? requestDetails.error : null,
          errorUpdatedAt: requestDetails.errorUpdatedAt,
        },
      ]),
    [
      pagedRequests.error,
      pagedRequests.errorUpdatedAt,
      props.detailRequestId,
      jobs.error,
      jobs.errorUpdatedAt,
      requestDetails.error,
      requestDetails.errorUpdatedAt,
      requests.error,
      requests.errorUpdatedAt,
      runtime.error,
      runtime.errorUpdatedAt,
      selectedWorkflowQuery.error,
      selectedWorkflowQuery.errorUpdatedAt,
      shouldFetchSelectedWorkflow,
    ],
  );

  useEffect(() => {
    if (!props.isCreateRequestOpen) {
      setCreateRequestBody(randomRequestExample);
      setCreateRequestError("");
    }
  }, [props.isCreateRequestOpen, randomRequestExample]);

  const operatorAction = useOperatorActionMutation(props.detailRequestId);
  const receiveMessage = useRequestMessageMutation(props.detailRequestId);
  const createRequest = useCreateOperatorRequestMutation({
    onSuccess: (request) => {
      setRequestTab("active");
      setRequestPage(1);
      setCreateRequestError("");
      props.onRequestCreated(request.requestId);
    },
    onError: (error) => {
      setCreateRequestError(
        error instanceof Error ? error.message : "failed to create request",
      );
    },
  });

  function changeWorkflowCommitHash(commitHash: string) {
    setWorkflowCommitHashFilter(
      commitHash === WORKFLOW_COMMIT_ALL_FILTER ? "all" : commitHash,
    );
    setRequestPage(1);
  }

  function changeRequestTab(tab: "active" | "incidents" | "history") {
    setRequestTab(tab);
    setRequestPage(1);
  }

  function changeRequestFilter(value: string) {
    setRequestFilter(value);
    setRequestPage(1);
  }

  function changeExecutionFilter(value: string) {
    setExecutionFilter(value);
    setRequestPage(1);
  }

  function prepareCreateRequest() {
    setCreateRequestBody(randomPayloadText(entrySchema, entryExample));
    setCreateRequestError("");
  }

  function useRandomCreateRequest() {
    setCreateRequestBody(randomPayloadText(entrySchema, entryExample));
    setCreateRequestError("");
  }

  function submitCreateRequest() {
    setCreateRequestError("");
    let payload: unknown;
    try {
      payload = JSON.parse(createRequestBody);
    } catch (error) {
      setCreateRequestError(
        error instanceof Error ? error.message : "invalid JSON payload",
      );
      return;
    }
    const validation = validatePayloadText(createRequestBody, entrySchema);
    if (!validation.valid) {
      setCreateRequestError(validation.issues.slice(0, 4).join(" "));
      return;
    }
    createRequest.mutate(payload);
  }

  function restartRequest(request: Request) {
    if (!request.incident) {
      return;
    }
    operatorAction.mutate({
      requestId: request.requestId,
      payload: {
        action: "restart",
        expectedRevision: request.revision,
        executionId: request.incident.executionId,
        blockId: request.incident.blockId,
      },
    });
  }

  function cancelRequest(request: Request) {
    operatorAction.mutate({
      requestId: request.requestId,
      payload: {
        action: "cancel",
        expectedRevision: request.revision,
      },
    });
  }

  function sendRequestMessage(
    request: Request,
    executionId: string,
    topic: string,
  ) {
    receiveMessage.mutate({
      requestId: request.requestId,
      executionId,
      topic,
    });
  }

  return {
    allRequests,
    changeExecutionFilter,
    changeRequestFilter,
    changeRequestTab,
    changeWorkflowCommitHash,
    commitOptions,
    counts,
    createRequest,
    createRequestBody,
    createRequestError,
    createRequestValidation,
    detailRequest,
    effectiveWorkflowCommitHashFilter,
    executionFilter,
    jobs,
    isRequestActionPending:
      operatorAction.isPending || receiveMessage.isPending,
    isWorkbenchOpen,
    pagedRequests,
    prepareCreateRequest,
    randomRequestExample,
    requestFilter,
    requestPage,
    requestTab,
    runtime,
    scopedRequests,
    selectedWorkflowQuery,
    setCreateRequestBody,
    setCreateRequestError,
    setIsWorkbenchOpen,
    setRequestPage,
    submitCreateRequest,
    useRandomCreateRequest,
    cancelRequest,
    restartRequest,
    sendRequestMessage,
    syncErrorNotice,
    tokens,
    visibleRequests,
    workflow,
  };
}

function buildSyncErrorNotice(
  queries: Array<{
    label: string;
    error: unknown;
    errorUpdatedAt: number;
  }>,
): SyncErrorNotice | null {
  const failedQuery = queries.find((query) => query.error);
  if (!failedQuery) {
    return null;
  }

  const message = errorMessage(failedQuery.error);
  return {
    id: `${failedQuery.label}:${failedQuery.errorUpdatedAt}:${message}`,
    title: "Sync timeout",
    message: `${failedQuery.label} refresh failed. ${message}`,
  };
}

function errorMessage(error: unknown) {
  if (error instanceof Error && error.message) {
    return error.message;
  }
  if (typeof error === "string" && error) {
    return error;
  }
  return "The operator API did not respond before the refresh deadline.";
}
