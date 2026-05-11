import type { UseMutationOptions } from "@tanstack/react-query";

import {
  queryOptions,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";

import { api } from "./client";

type ValidationIssueResponse = {
  type: string;
  path: string;
  value?: string;
  message: string;
  fix: string;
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

type ModelerStateResponse = {
  workflowPath: string;
  sourceHash: string;
  sourceUpdatedAt: string;
  valid: boolean;
  issues?: ValidationIssueResponse[];
  definition: WorkflowDocResponse;
};

export type SaveLayoutPayload = {
  flow?: string;
  sourceHash: string;
  blocks: {
    blockId: string;
    x: number;
    y: number;
  }[];
};

const modelerWorkflowQueryKey = ["modeler-workflow"] as const;

const modelerWorkflowQueryOptions = () =>
  queryOptions({
    queryKey: modelerWorkflowQueryKey,
    queryFn: async ({ signal }) => {
      const response = await api.get("/api/v1/modeler/workflow", { signal });
      return response.data as ModelerStateResponse;
    },
    refetchInterval: 1500,
  });

async function saveModelerLayout(payload: SaveLayoutPayload) {
  const response = await api.put("/api/v1/modeler/layout", payload);
  return response.data as ModelerStateResponse;
}

export function useModelerWorkflowQuery() {
  return useQuery(modelerWorkflowQueryOptions());
}

export function useSaveModelerLayoutMutation(
  options?: UseMutationOptions<ModelerStateResponse, Error, SaveLayoutPayload>,
) {
  const queryClient = useQueryClient();

  return useMutation({
    ...options,
    mutationFn: saveModelerLayout,
    onSuccess: (data, variables, onMutateResult, context) => {
      queryClient.setQueryData(modelerWorkflowQueryKey, data);
      options?.onSuccess?.(data, variables, onMutateResult, context);
    },
  });
}
