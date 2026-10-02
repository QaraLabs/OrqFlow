import { useDeferredValue, useEffect, useMemo, useState } from "react";

import { useWorkflowOverview, useWorkflowVersions } from "@/lib/api/operations";
import {
  REQUEST_PAGE_SIZE,
  useJobsQuery,
  useOperatorActionMutation,
  useRequestDetailsQuery,
  useRequestMessageMutation,
  useRequestsPageQuery,
  useRequestsQuery,
  useWorkflowsQuery,
} from "@/lib/api/operator";

import type { Request } from "./types";

import { overviewTokens } from "./operations-state";
import {
  buildWorkflowOptions,
  filterRequestsByWorkflowId,
} from "./operator-state";

const SELECTED_WORKFLOW_ID_STORAGE_KEY = "orqflow.operator.workflowId";

function readStoredWorkflowId(): string {
  try {
    return (
      globalThis.localStorage.getItem(SELECTED_WORKFLOW_ID_STORAGE_KEY) ?? ""
    );
  } catch {
    return "";
  }
}

function persistWorkflowId(workflowId: string) {
  try {
    globalThis.localStorage.setItem(
      SELECTED_WORKFLOW_ID_STORAGE_KEY,
      workflowId,
    );
  } catch {}
}

export type SyncErrorNotice = {
  id: string;
  title: string;
  message: string;
};

export function useOperatorRuntime(props: { detailRequestId: string }) {
  const [requestFilter, setRequestFilter] = useState("");
  const [requestTab, setRequestTab] = useState<
    "active" | "incidents" | "history"
  >("active");
  const [selectedWorkflowId, setSelectedWorkflowId] =
    useState<string>(readStoredWorkflowId);
  const [requestPage, setRequestPage] = useState(1);
  const [selectedSnapshotId, setSelectedSnapshotId] = useState("");
  const requestFilterDeferred = useDeferredValue(requestFilter);

  const workflows = useWorkflowsQuery();
  const jobs = useJobsQuery();
  const requests = useRequestsQuery();
  const allRequests = useMemo(() => requests.data ?? [], [requests.data]);
  const activeWorkflows = useMemo(() => workflows.data ?? [], [workflows.data]);
  const workflowOptions = useMemo(
    () => buildWorkflowOptions(activeWorkflows),
    [activeWorkflows],
  );

  useEffect(() => {
    const firstWorkflowId = workflowOptions.at(0)?.workflowId;
    if (firstWorkflowId) {
      setSelectedWorkflowId((current) =>
        workflowOptions.some((option) => option.workflowId === current)
          ? current
          : firstWorkflowId,
      );
    }
  }, [workflowOptions]);

  useEffect(() => {
    if (!selectedWorkflowId) {
      return;
    }
    persistWorkflowId(selectedWorkflowId);
  }, [selectedWorkflowId]);

  const effectiveWorkflowId = workflowOptions.some(
    (option) => option.workflowId === selectedWorkflowId,
  )
    ? selectedWorkflowId
    : (workflowOptions.at(0)?.workflowId ?? "");
  const pagedRequests = useRequestsPageQuery({
    tab: requestTab,
    workflowId: effectiveWorkflowId,
    requestSearch: requestFilterDeferred,
    page: requestPage,
    pageSize: REQUEST_PAGE_SIZE,
  });
  const requestDetails = useRequestDetailsQuery(props.detailRequestId);

  const scopedRequests = useMemo(
    () => filterRequestsByWorkflowId(allRequests, effectiveWorkflowId),
    [allRequests, effectiveWorkflowId],
  );
  const activeSnapshot = activeWorkflows.find(
    (snapshot) => snapshot.definition.name === effectiveWorkflowId,
  );
  const versions = useWorkflowVersions(effectiveWorkflowId);
  const workflowSnapshot =
    versions.data?.find(
      (snapshot) => snapshot.snapshotId === selectedSnapshotId,
    ) ?? activeSnapshot;
  const workflow = workflowSnapshot?.definition;
  const overview = useWorkflowOverview(
    effectiveWorkflowId,
    workflowSnapshot?.snapshotId ?? "",
  );
  const detailRequest =
    requestDetails.data ??
    allRequests.find((request) => request.requestId === props.detailRequestId);
  const tokens = useMemo(() => overviewTokens(overview.data), [overview.data]);
  const counts = overview.data?.counts ?? {
    active: 0,
    incidents: 0,
    history: 0,
  };
  const visibleRequests = pagedRequests.data?.items ?? [];
  const syncErrorNotice = useMemo(
    () =>
      buildSyncErrorNotice([
        {
          label: "Activity",
          error: overview.error,
          errorUpdatedAt: overview.errorUpdatedAt,
        },
        {
          label: "Versions",
          error: versions.error,
          errorUpdatedAt: versions.errorUpdatedAt,
        },
        {
          label: "Workflows",
          error: workflows.error,
          errorUpdatedAt: workflows.errorUpdatedAt,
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
      overview.error,
      overview.errorUpdatedAt,
      versions.error,
      versions.errorUpdatedAt,
      pagedRequests.error,
      pagedRequests.errorUpdatedAt,
      props.detailRequestId,
      jobs.error,
      jobs.errorUpdatedAt,
      requestDetails.error,
      requestDetails.errorUpdatedAt,
      requests.error,
      requests.errorUpdatedAt,
      workflows.error,
      workflows.errorUpdatedAt,
    ],
  );

  const operatorAction = useOperatorActionMutation(props.detailRequestId);
  const receiveMessage = useRequestMessageMutation(props.detailRequestId);

  function changeWorkflowId(workflowId: string) {
    setSelectedWorkflowId(workflowId);
    setSelectedSnapshotId("");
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
    payload: Record<string, unknown>,
  ) {
    return receiveMessage.mutateAsync({
      requestId: request.requestId,
      executionId,
      topic,
      payload,
    });
  }

  return {
    allRequests,
    changeRequestFilter,
    changeRequestTab,
    changeWorkflowId,
    counts,
    detailRequest,
    effectiveWorkflowId,
    jobs,
    isRequestActionPending:
      operatorAction.isPending || receiveMessage.isPending,
    pagedRequests,
    requestFilter,
    requestPage,
    requestTab,
    scopedRequests,
    selectedWorkflowId: effectiveWorkflowId,
    setRequestPage,
    cancelRequest,
    restartRequest,
    sendRequestMessage,
    syncErrorNotice,
    tokens,
    visibleRequests,
    workflow,
    workflowSnapshot,
    activeSnapshot,
    versions,
    overview,
    setSelectedSnapshotId,
    workflowOptions,
    workflows,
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
