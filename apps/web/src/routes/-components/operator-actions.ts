import { useMutation, useQueryClient } from "@tanstack/react-query";

import { postJSON } from "@/api/client";
import type { Request } from "./types";
import { invalidateOperatorQueries } from "./operator-queries";

export function useOperatorActions(input: {
  detailRequestId: string;
  onRequestCreated: (requestId: string) => void;
  onCreateError: (message: string) => void;
}) {
  const queryClient = useQueryClient();
  const invalidate = () =>
    invalidateOperatorQueries(queryClient, input.detailRequestId);

  const operatorAction = useMutation({
    mutationFn: ({
      requestId,
      payload,
    }: {
      requestId: string;
      payload: unknown;
    }) => postJSON(`/api/v1/operator/requests/${requestId}/actions`, payload),
    onSuccess: () => {
      void invalidate();
    },
  });

  const receiveMessage = useMutation({
    mutationFn: ({
      requestId,
      executionId,
      topic,
    }: {
      requestId: string;
      executionId: string;
      topic: string;
    }) =>
      postJSON(
        `/api/v1/requests/${requestId}/executions/${executionId}/messages/${topic}`,
        {
          payload: {
            approved_by: "operator",
            comment: "Approved from OrqFlow Operator",
            received_at: new Date().toISOString(),
          },
        },
      ),
    onSuccess: () => {
      void invalidate();
    },
  });

  const createRequest = useMutation({
    mutationFn: (payload: unknown) =>
      postJSON<Request>("/api/v1/operator/requests", payload),
    onSuccess: (request) => {
      void invalidateOperatorQueries(queryClient, request.requestId);
      input.onRequestCreated(request.requestId);
    },
    onError: (error) => {
      input.onCreateError(
        error instanceof Error ? error.message : "failed to create request",
      );
    },
  });

  return { operatorAction, receiveMessage, createRequest };
}
