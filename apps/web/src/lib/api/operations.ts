import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";

import type {
  RequestEvent,
  WorkflowSnapshot,
} from "@/routes/-components/types";

import { api } from "./client";
import { RUNTIME_REFETCH_INTERVAL_MS } from "./operator";

export type GraphChange = {
  path: string;
  kind: string;
  before?: unknown;
  after?: unknown;
};
export type GraphDiff = {
  executableChanged: boolean;
  presentationChanged: boolean;
  changes: GraphChange[];
};
export type MigrationInput = {
  targetSnapshotId: string;
  mapping: Record<string, string>;
  expectedRevision: number;
};
export type MigrationPreview = {
  sourceSnapshotId: string;
  targetSnapshotId: string;
  expectedRevision: number;
  canMigrate: boolean;
  issues: Array<{ id?: string; path: string; code: string; message: string }>;
  diff: GraphDiff;
};
export type WorkflowOverview = {
  counts: { active: number; incidents: number; history: number };
  activity: Array<{
    blockId: string;
    active: number;
    waiting: number;
    incidents: number;
  }>;
  snapshots: Array<{ snapshotId: string; count: number }>;
};
export type HumanTask = {
  taskId: string;
  requestId: string;
  executionId: string;
  workflowId: string;
  workflowSnapshotId: string;
  blockId: string;
  topic: string;
  title: string;
  assignee?: string;
  candidateUsers?: string[];
  candidateGroups?: string[];
  formKey?: string;
  dueAt?: string;
  followUpAt?: string;
  revision: number;
};
export type Page<T> = {
  items: T[];
  total: number;
  page: number;
  pageSize: number;
};

const workflowPath = (id: string) =>
  `/api/v1/operator/workflows/${encodeURIComponent(id)}`;
const requestPath = (id: string) =>
  `/api/v1/operator/requests/${encodeURIComponent(id)}`;

export function useSnapshot(snapshotId: string) {
  return useQuery({
    queryKey: ["snapshot", snapshotId],
    enabled: Boolean(snapshotId),
    staleTime: Infinity,
    queryFn: async ({ signal }) =>
      (
        await api.get<WorkflowSnapshot>(
          `/api/v1/operator/snapshots/${encodeURIComponent(snapshotId)}`,
          { signal },
        )
      ).data,
  });
}

export function useWorkflowVersions(workflowId: string) {
  return useQuery({
    queryKey: ["versions", workflowId],
    enabled: Boolean(workflowId),
    queryFn: async ({ signal }) =>
      (
        await api.get<WorkflowSnapshot[]>(
          `${workflowPath(workflowId)}/versions`,
          { signal },
        )
      ).data,
    refetchInterval: RUNTIME_REFETCH_INTERVAL_MS,
  });
}

export function useWorkflowOverview(workflowId: string, snapshotId: string) {
  return useQuery({
    queryKey: ["overview", workflowId, snapshotId],
    enabled: Boolean(workflowId && snapshotId),
    queryFn: async ({ signal }) =>
      (
        await api.get<WorkflowOverview>(
          `${workflowPath(workflowId)}/overview`,
          { signal, params: { snapshotId } },
        )
      ).data,
    refetchInterval: RUNTIME_REFETCH_INTERVAL_MS,
  });
}

export function useVersionComparison(
  workflowId: string,
  from: string,
  to: string,
) {
  return useQuery({
    queryKey: ["version-comparison", workflowId, from, to],
    enabled: Boolean(workflowId && from && to),
    staleTime: Infinity,
    queryFn: async ({ signal }) =>
      (
        await api.get<GraphDiff>(`${workflowPath(workflowId)}/compare`, {
          signal,
          params: { from, to },
        })
      ).data,
  });
}

export function useRequestEvents(requestId: string, page: number) {
  return useQuery({
    queryKey: ["events", requestId, page],
    enabled: Boolean(requestId),
    queryFn: async ({ signal }) =>
      (
        await api.get<Page<RequestEvent>>(`${requestPath(requestId)}/events`, {
          signal,
          params: { page, pageSize: 50 },
        })
      ).data,
    refetchInterval: RUNTIME_REFETCH_INTERVAL_MS,
  });
}

export function useMigrationPreview(requestId: string) {
  return useMutation({
    mutationFn: async (input: MigrationInput) =>
      (
        await api.post<MigrationPreview>(
          `${requestPath(requestId)}/migration/preview`,
          input,
        )
      ).data,
  });
}

export function useMigration(requestId: string) {
  const cache = useQueryClient();
  return useMutation({
    mutationFn: async (input: MigrationInput) =>
      (await api.post(`${requestPath(requestId)}/migration`, input)).data,
    onSuccess: () =>
      cache.invalidateQueries({
        predicate: ({ queryKey }) =>
          [
            "requests",
            "request",
            "requests-page",
            "tasks",
            "events",
            "overview",
            "jobs",
          ].includes(String(queryKey[0])),
      }),
  });
}

export function useTasks(workflowId: string, page: number) {
  return useQuery({
    queryKey: ["tasks", workflowId, page],
    enabled: Boolean(workflowId),
    queryFn: async ({ signal }) =>
      (
        await api.get<Page<HumanTask>>("/api/v1/operator/tasks", {
          signal,
          params: { workflowId, page, pageSize: 30 },
        })
      ).data,
    refetchInterval: RUNTIME_REFETCH_INTERVAL_MS,
  });
}

export function useTaskAction() {
  const cache = useQueryClient();
  return useMutation({
    mutationFn: async (input: {
      taskId: string;
      action: "complete" | "claim";
      expectedRevision: number;
      output?: Record<string, unknown>;
      assignee?: string;
    }) => {
      const { taskId, action, ...payload } = input;
      return (
        await api.post(
          `/api/v1/operator/tasks/${encodeURIComponent(taskId)}/${action}`,
          payload,
        )
      ).data;
    },
    onSuccess: () =>
      cache.invalidateQueries({
        predicate: ({ queryKey }) =>
          [
            "requests",
            "request",
            "requests-page",
            "tasks",
            "events",
            "overview",
            "jobs",
          ].includes(String(queryKey[0])),
      }),
  });
}
