import { queryOptions } from "@tanstack/react-query";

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

type SaveLayoutPayload = {
  flow?: string;
  sourceHash: string;
  blocks: {
    blockId: string;
    x: number;
    y: number;
  }[];
};

export const modelerWorkflowQueryOptions = () =>
  queryOptions({
    queryKey: ["modeler-workflow"],
    queryFn: async ({ signal }) => {
      const response = await api.get("/api/v1/modeler/workflow", { signal });
      return response.data as ModelerStateResponse;
    },
    refetchInterval: 1500,
  });

export async function saveModelerLayout(payload: SaveLayoutPayload) {
  const response = await api.put("/api/v1/modeler/layout", payload);
  return response.data as ModelerStateResponse;
}
