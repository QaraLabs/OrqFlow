import type { QueryClient } from "@tanstack/react-query";
import { useQuery } from "@tanstack/react-query";

import { getJSON } from "@/api/client";
import type { Request, RuntimeSummary } from "./types";
import {
  REQUEST_PAGE_SIZE,
  RUNTIME_REFETCH_INTERVAL_MS,
  type RequestTab,
  type RequestsPage,
} from "./operator-state";

export const operatorQueryKeys = {
  runtime: ["runtime"] as const,
  requests: ["requests"] as const,
  requestsPage: ["requests-page"] as const,
  request: (requestId: string) => ["request", requestId] as const,
};

export function invalidateOperatorQueries(
  queryClient: Pick<QueryClient, "invalidateQueries">,
  detailRequestId: string,
) {
  const invalidations = [
    queryClient.invalidateQueries({ queryKey: operatorQueryKeys.requests }),
    queryClient.invalidateQueries({ queryKey: operatorQueryKeys.requestsPage }),
    queryClient.invalidateQueries({ queryKey: operatorQueryKeys.runtime }),
  ];
  if (detailRequestId) {
    invalidations.push(
      queryClient.invalidateQueries({
        queryKey: operatorQueryKeys.request(detailRequestId),
      }),
    );
  }
  return Promise.all(invalidations);
}

export function useOperatorQueries(input: {
  requestTab: RequestTab;
  requestFilter: string;
  executionFilter: string;
  workflowCommitHash: string;
  requestPage: number;
  detailRequestId: string;
}) {
  const runtime = useQuery({
    queryKey: operatorQueryKeys.runtime,
    queryFn: () => getJSON<RuntimeSummary>("/api/v1/operator/runtime"),
    refetchInterval: RUNTIME_REFETCH_INTERVAL_MS,
  });
  const requests = useQuery({
    queryKey: operatorQueryKeys.requests,
    queryFn: () => getJSON<Request[]>("/api/v1/operator/requests"),
    refetchInterval: RUNTIME_REFETCH_INTERVAL_MS,
  });
  const pagedRequests = useQuery({
    queryKey: [
      ...operatorQueryKeys.requestsPage,
      input.requestTab,
      input.requestFilter,
      input.executionFilter,
      input.workflowCommitHash,
      input.requestPage,
    ],
    queryFn: () => {
      const params = new URLSearchParams({
        tab: input.requestTab,
        workflowCommitHash: input.workflowCommitHash,
        requestSearch: input.requestFilter,
        executionSearch: input.executionFilter,
        page: String(input.requestPage),
        pageSize: String(REQUEST_PAGE_SIZE),
      });
      return getJSON<RequestsPage>(
        `/api/v1/operator/requests/search?${params}`,
      );
    },
    refetchInterval: RUNTIME_REFETCH_INTERVAL_MS,
  });
  const requestDetails = useQuery({
    queryKey: operatorQueryKeys.request(input.detailRequestId),
    queryFn: () =>
      getJSON<Request>(`/api/v1/requests/${input.detailRequestId}`),
    enabled: Boolean(input.detailRequestId),
    refetchInterval: RUNTIME_REFETCH_INTERVAL_MS,
  });

  return { runtime, requests, pagedRequests, requestDetails };
}
