import type { BlockKind } from "./block-metadata";
import type { BlockStatus, ExecutionStatus, RequestStatus } from "./status";

export type ValidationIssue = {
  type: string;
  path: string;
  value?: string;
  message: string;
  fix: string;
};

export type RequestEvent = {
  eventId: string;
  executionId?: string;
  type: string;
  message: string;
  payload?: Record<string, unknown>;
  correlationId?: string;
  occurredAt: string;
};

export type Execution = {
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

export type BlockState = {
  blockId: string;
  status: BlockStatus;
  executionId?: string;
  activatedAt?: string;
  completedAt?: string;
  wakeUpAt?: string;
  lastError?: string;
  waitingTopic?: string;
};

export type Request = {
  requestId: string;
  workflowName?: string;
  workflowSnapshotId?: string;
  workflowCommitHash: string;
  workflowShortCommitHash?: string;
  workflowSourceRef?: string;
  status: RequestStatus;
  createdAt: string;
  updatedAt: string;
  revision: number;
  context: Record<string, unknown>;
  blocks: Record<string, BlockState>;
  activeExecutions: Execution[];
  incident?: {
    executionId: string;
    blockId: string;
    reason: string;
    createdAt: string;
  };
  events?: RequestEvent[];
  metadata?: Record<string, string>;
};

export type WorkflowBlock = {
  id: string;
  title: string;
  kind: BlockKind | string;
  description?: string;
  deprecated?: string;
  outgoing?: WorkflowEdge[];
  topic?: string;
  backend?: string;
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

export type WorkflowEdge = {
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

export type WorkflowDoc = {
  name: string;
  description?: string;
  entry?: {
    description?: string;
    example?: Record<string, unknown>;
    schema?: Record<string, unknown>;
  };
  blocks: WorkflowBlock[];
};

export type RuntimeSummary = {
  system: {
    now: string;
  };
  deployments?: WorkflowDeploymentSummary[];
  activeRequests: number;
  completedRequests: number;
  incidentRequests: number;
  operatorCreateRequestsEnabled?: boolean;
  workflowDefinition: WorkflowDoc;
  workflowStatus: {
    healthy: boolean;
    snapshotId?: string;
    commitHash?: string;
    shortCommitHash?: string;
    sourceRef?: string;
    sourceGraphHash?: string;
    lastError?: string;
    contractUpdatedAt?: string;
    validationIssues?: ValidationIssue[];
  };
  recentEvents: RequestEvent[];
};

export type WorkflowDeploymentSummary = {
  deploymentId: string;
  status: string;
  snapshotId?: string;
  commitHash: string;
  shortCommitHash?: string;
  sourceRef?: string;
  workflowPath?: string;
  snapshotCommitHash: string;
  createdAt: string;
};

export type Modal =
  | null
  | "request-details"
  | "issues"
  | "runtime"
  | "block"
  | "create-request";
