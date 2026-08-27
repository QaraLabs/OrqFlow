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

export type ServiceJobStatus = "available" | "leased" | "completed" | "failed";

export type ServiceJob = {
  idempotencyKey: string;
  requestId: string;
  executionId: string;
  blockId: string;
  topic: string;
  status: ServiceJobStatus;
  workerId?: string;
  leaseExpiresAt?: string;
  attempt: number;
  availableAt: string;
  createdAt: string;
  updatedAt: string;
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

export type WorkflowCommitSummary = {
  commitHash: string;
  shortCommitHash?: string;
  sourceRef?: string;
  latestRequestAt: string;
  activeRequests: number;
  completedRequests: number;
  incidentRequests: number;
  totalRequests: number;
};

export type WorkflowBlock = {
  id: string;
  title: string;
  kind: BlockKind | string;
  sourceName?: string;
  description?: string;
  deprecated?: string;
  outgoing?: WorkflowEdge[];
  topic?: string;
  backend?: string;
  duration?: string;
  timeout?: string;
  cube?: string;
  task?: string;
  receiver?: string;
  mode?: string;
  endStatus?: string;
  rollback?: boolean;
  note?: string;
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
  loopRole?: OrqFlowRouteRole;
  delay?: string;
  layout?: {
    annotationX?: number;
    annotationY?: number;
  };
};

export type OrqImport = {
  path: string;
  alias: string;
};

export type OrqBackend = {
  name: string;
  sources?: string[];
  default?: boolean;
};

export type OrqAlias = {
  name: string;
  targetType: {
    name: string;
    repeated?: boolean;
  };
};

export type OrqField = {
  name: string;
  type: {
    name: string;
    repeated?: boolean;
  };
  tag: number;
  attributes?: string[];
  deprecated?: string;
};

export type OrqRelation = {
  name: string;
  target: {
    name: string;
    repeated?: boolean;
  };
  localField: string;
  remoteType: string;
  remoteField: string;
};

export type OrqStruct = {
  kind: "entity" | "type" | "event" | "command";
  name: string;
  fields?: OrqField[];
  relations?: OrqRelation[];
  deprecated?: string;
};

export type OrqEnum = {
  name: string;
  values?: Array<{
    name: string;
    value: number;
    deprecated?: string;
  }>;
  deprecated?: string;
};

export type OrqReceiver = {
  name: string;
  accepts: string;
  returns?: string;
  backend?: string;
  idempotencyKey?: string;
  timeout?: string;
  emits?: string[];
  deprecated?: string;
};

export type OrqCube = {
  name: string;
  input: string;
  output: string;
  backend?: string;
  errors?: string[];
  onErrors?: Array<{
    error: string;
    target: string;
  }>;
  retry?: {
    maxAttempts: number;
    backoff?: string;
  };
  onFail?: string;
  undo?: string;
  deprecated?: string;
};

export type OrqTask = {
  name: string;
  input: string;
  output?: string;
  backend?: string;
  timeout?: string;
  deprecated?: string;
};

export type OrqFlowRouteRole =
  | "repeat"
  | "exit"
  | "again"
  | "wait"
  | "time"
  | "join";

export type OrqFlowRoute = {
  target: string;
  condition?: string;
  default?: boolean;
  annotation?: string;
  role?: OrqFlowRouteRole;
  source?: string;
  delay?: string;
  optional?: boolean;
};

export type OrqFlowStep = {
  name: string;
  kind: BlockKind | string;
  cube?: string;
  task?: string;
  receiver?: string;
  duration?: string;
  timeout?: string;
  mode?: string;
  status?: string;
  rollback?: boolean;
  joinMode?: string;
  joinQuorum?: number;
  color?: "white" | "black" | "blue" | "green" | "amber" | "purple";
  next?: string;
  note?: string;
  routes?: OrqFlowRoute[];
  deprecated?: string;
};

export type OrqFlow = {
  name: string;
  receiver: string;
  steps?: OrqFlowStep[];
  returns?: string;
  deprecated?: string;
};

export type OrqLayout = {
  flow: string;
  blocks?: Array<{
    blockId: string;
    x: number;
    y: number;
  }>;
};

export type OrqDocument = {
  syntax: string;
  package: string;
  options?: Record<string, string>;
  imports?: OrqImport[];
  backends?: {
    declared?: boolean;
    entries?: OrqBackend[];
  };
  aliases?: OrqAlias[];
  structs?: OrqStruct[];
  enums?: OrqEnum[];
  receivers?: OrqReceiver[];
  cubes?: OrqCube[];
  tasks?: OrqTask[];
  flows?: OrqFlow[];
  layouts?: OrqLayout[];
};

export type OrqImportState = {
  path: string;
  alias: string;
  kind: "local" | "remote";
  editable: boolean;
  resolvedPath?: string;
  error?: string;
  exportedDeclarations?: Array<{
    name: string;
    kind: string;
  }>;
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
  workflowCommits?: WorkflowCommitSummary[];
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
