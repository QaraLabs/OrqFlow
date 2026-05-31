import type { UseMutationOptions } from "@tanstack/react-query";

import {
  queryOptions,
  useMutation,
  useQuery,
  useQueryClient,
} from "@tanstack/react-query";

import type { OrqDocument, OrqImportState } from "@/routes/-components/types";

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

type ModelerStateResponse = {
  workflowPath: string;
  sourceHash: string;
  sourceUpdatedAt: string;
  valid: boolean;
  issues?: ValidationIssueResponse[];
  definition: WorkflowDocResponse;
  document?: OrqDocument;
  imports?: OrqImportState[];
  sourceContent?: string;
  browserManaged?: boolean;
};

type RecentWorkflowResponse = {
  path: string;
  name: string;
  directory: string;
  openedAt: string;
  exists: boolean;
};

type ModelerHomeResponse = {
  activeWorkflowPath?: string;
  recent: RecentWorkflowResponse[];
};

export type OpenWorkflowContentPayload = {
  name: string;
  content: string;
  lastModified?: string;
};

export type SaveLayoutPayload = {
  flow?: string;
  sourceHash: string;
  blocks: {
    blockId: string;
    x: number;
    y: number;
  }[];
  edges?: {
    edgeId: string;
    from: string;
    to: string;
    annotation: string;
  }[];
};

export type SaveDocumentPayload = {
  sourceHash: string;
  document: OrqDocument;
};

const modelerWorkflowQueryKey = ["modeler-workflow"] as const;
const modelerHomeQueryKey = ["modeler-home"] as const;
const modelerDocumentQueryKey = ["modeler-document"] as const;

const modelerWorkflowQueryOptions = (enabled = true) =>
  queryOptions({
    queryKey: modelerWorkflowQueryKey,
    queryFn: async ({ signal }) => {
      const response = await api.get("/api/v1/modeler/workflow", { signal });
      return response.data as ModelerStateResponse;
    },
    refetchInterval: 1500,
    enabled,
  });

const modelerHomeQueryOptions = () =>
  queryOptions({
    queryKey: modelerHomeQueryKey,
    queryFn: async ({ signal }) => {
      const response = await api.get("/api/v1/modeler/home", { signal });
      return response.data as ModelerHomeResponse;
    },
  });

const modelerDocumentQueryOptions = (enabled = true) =>
  queryOptions({
    queryKey: modelerDocumentQueryKey,
    queryFn: async ({ signal }) => {
      const response = await api.get("/api/v1/modeler/document", { signal });
      return response.data as ModelerStateResponse;
    },
    refetchInterval: 1500,
    enabled,
  });

async function saveModelerLayout(payload: SaveLayoutPayload) {
  const response = await api.put("/api/v1/modeler/layout", payload);
  return response.data as ModelerStateResponse;
}

async function openModelerWorkflow(path: string) {
  const response = await api.post("/api/v1/modeler/open", { path });
  return response.data as ModelerStateResponse;
}

async function openModelerWorkflowContent(payload: OpenWorkflowContentPayload) {
  const response = await api.post("/api/v1/modeler/open-content", payload);
  return response.data as ModelerStateResponse;
}

async function saveModelerDocument(payload: SaveDocumentPayload) {
  const response = await api.put("/api/v1/modeler/document", payload);
  return response.data as ModelerStateResponse;
}

export function useModelerHomeQuery() {
  return useQuery(modelerHomeQueryOptions());
}

export function useModelerWorkflowQuery(enabled = true) {
  return useQuery(modelerWorkflowQueryOptions(enabled));
}

export function useModelerDocumentQuery(enabled = true) {
  return useQuery(modelerDocumentQueryOptions(enabled));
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
      queryClient.setQueryData(modelerDocumentQueryKey, data);
      void queryClient.invalidateQueries({ queryKey: modelerHomeQueryKey });
      options?.onSuccess?.(data, variables, onMutateResult, context);
    },
  });
}

export function useSaveModelerDocumentMutation(
  options?: UseMutationOptions<
    ModelerStateResponse,
    Error,
    SaveDocumentPayload
  >,
) {
  const queryClient = useQueryClient();

  return useMutation({
    ...options,
    mutationFn: saveModelerDocument,
    onSuccess: (data, variables, onMutateResult, context) => {
      queryClient.setQueryData(modelerWorkflowQueryKey, data);
      queryClient.setQueryData(modelerDocumentQueryKey, data);
      void queryClient.invalidateQueries({ queryKey: modelerHomeQueryKey });
      options?.onSuccess?.(data, variables, onMutateResult, context);
    },
  });
}

export function useOpenModelerWorkflowMutation(
  options?: UseMutationOptions<ModelerStateResponse, Error, string>,
) {
  const queryClient = useQueryClient();

  return useMutation({
    ...options,
    mutationFn: openModelerWorkflow,
    onSuccess: (data, variables, onMutateResult, context) => {
      queryClient.setQueryData(modelerWorkflowQueryKey, data);
      queryClient.setQueryData(modelerDocumentQueryKey, data);
      void queryClient.invalidateQueries({ queryKey: modelerHomeQueryKey });
      options?.onSuccess?.(data, variables, onMutateResult, context);
    },
  });
}

export function useOpenModelerWorkflowContentMutation(
  options?: UseMutationOptions<
    ModelerStateResponse,
    Error,
    OpenWorkflowContentPayload
  >,
) {
  const queryClient = useQueryClient();

  return useMutation({
    ...options,
    mutationFn: openModelerWorkflowContent,
    onSuccess: (data, variables, onMutateResult, context) => {
      queryClient.setQueryData(modelerWorkflowQueryKey, data);
      queryClient.setQueryData(modelerDocumentQueryKey, data);
      void queryClient.invalidateQueries({ queryKey: modelerHomeQueryKey });
      options?.onSuccess?.(data, variables, onMutateResult, context);
    },
  });
}
