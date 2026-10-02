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
  scopeId?: string;
  scopeInterruptId?: string;
  taskId?: string;
  taskTopic?: string;
  activationSequence?: number;
  localVariables?: Record<string, unknown>;
  activityVariables?: Record<string, unknown>;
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
  businessKey?: string;
  workflowId: string;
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
  sourceName?: string;
  parentId?: string;
  childStart?: string;
  sourceKind?: string;
  position?: { x: number; y: number; width: number; height: number };
  inputMappings?: WorkflowMapping[];
  outputMappings?: WorkflowMapping[];
  description?: string;
  deprecated?: string;
  outgoing?: WorkflowEdge[];
  topic?: string;
  duration?: string;
  timeout?: string;
  cube?: string;
  task?: string;
  humanTask?: {
    assignee?: string;
    candidateUsers?: string;
    candidateGroups?: string;
    formKey?: string;
    dueDate?: string;
    followUpDate?: string;
  };
  receiver?: string;
  mode?: string;
  endStatus?: string;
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

export type WorkflowMapping = {
  name: string;
  expression?: string;
  value?: unknown;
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

export type WorkflowScope = {
  id: string;
  activityId?: string;
  blocks: string[];
  interrupts: Array<{
    id: string;
    target: string;
    duration?: string;
    condition?: string;
  }>;
};

export type OrqImport = {
  path: string;
  alias: string;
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

export type OrqStruct = {
  kind: "entity" | "type" | "event" | "command";
  name: string;
  fields?: OrqField[];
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
  idempotencyKey?: string;
  timeout?: string;
  emits?: string[];
  deprecated?: string;
};

export type OrqCube = {
  name: string;
  input: string;
  output: string;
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
  deprecated?: string;
};

export type OrqTask = {
  name: string;
  input: string;
  output?: string;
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

export type OrqDocument = {
  syntax: string;
  package: string;
  options?: Record<string, string>;
  imports?: OrqImport[];
  aliases?: OrqAlias[];
  structs?: OrqStruct[];
  enums?: OrqEnum[];
  receivers?: OrqReceiver[];
  cubes?: OrqCube[];
  tasks?: OrqTask[];
  flows?: OrqFlow[];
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
  schemaVersion?: string;
  semantics?: string;
  name: string;
  description?: string;
  entry?: {
    description?: string;
    example?: Record<string, unknown>;
    schema?: Record<string, unknown>;
  };
  blocks: WorkflowBlock[];
  scopes?: WorkflowScope[];
};

export type WorkflowSnapshot = {
  snapshotId: string;
  commitHash: string;
  shortCommitHash?: string;
  sourceRef?: string;
  sourceGraphHash?: string;
  revision: number;
  lifecycle: string;
  definition: WorkflowDoc;
  sourceContract?: string;
  publishedAt: string;
  lastContractUpdatedAt?: string;
  validationIssues?: ValidationIssue[];
};

export type Modal = null | "request-details" | "block";
