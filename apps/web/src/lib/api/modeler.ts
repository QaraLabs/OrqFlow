import { useMutation, useQueryClient } from "@tanstack/react-query";

import type { ModelerDefinition } from "@/routes/-components/modeler/modeler-state";

import { api } from "./client";

export type ModelerIssue = {
  code: string;
  path: string;
  id?: string;
  message: string;
};

export type ImportWorkflowResult = {
  definition?: ModelerDefinition;
  issues: ModelerIssue[];
  report?: Record<string, unknown>;
  valid: boolean;
};

export type ValidateWorkflowResult = {
  valid: boolean;
  issues: ModelerIssue[];
};

export type DeploymentResult = {
  status: string;
  snapshot: {
    snapshotId: string;
    revision: number;
    shortCommitHash?: string;
  };
};

export function useImportWorkflowMutation() {
  return useMutation({
    mutationFn: async (input: { filename: string; content: string }) =>
      (await api.post<ImportWorkflowResult>("/api/v1/modeler/import", input))
        .data,
  });
}

export function useValidateWorkflowMutation() {
  return useMutation({
    mutationFn: async (definition: ModelerDefinition) =>
      (
        await api.post<ValidateWorkflowResult>("/api/v1/modeler/validate", {
          definition,
        })
      ).data,
  });
}

export function useDeployModelerWorkflowMutation() {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: async (definition: ModelerDefinition) =>
      (
        await api.post<DeploymentResult>("/api/v1/deployments", {
          activate: true,
          source: {
            type: "local",
            path: `${definition.name}.orq.json`,
            content: JSON.stringify(definition),
          },
        })
      ).data,
    onSuccess: async (_result, definition) => {
      await Promise.all([
        queryClient.invalidateQueries({ queryKey: ["workflows"] }),
        queryClient.invalidateQueries({
          queryKey: ["versions", definition.name],
        }),
        queryClient.invalidateQueries({
          queryKey: ["overview", definition.name],
        }),
      ]);
    },
  });
}
