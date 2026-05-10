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
  status: string;
  waitingTopic?: string;
  wakeUpAt?: string;
  attempts?: number;
  updatedAt: string;
  startedAt: string;
};

export type BlockState = {
  blockId: string;
  status: string;
  executionId?: string;
  activatedAt?: string;
  completedAt?: string;
  wakeUpAt?: string;
  lastError?: string;
  waitingTopic?: string;
};

export type Request = {
  requestId: string;
  workflowCommitHash: string;
  status: string;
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
};

export type WorkflowBlock = {
  id: string;
  title: string;
  kind: string;
  description?: string;
  deprecated?: string;
  outgoing?: WorkflowEdge[];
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
  activeRequests: number;
  completedRequests: number;
  incidentRequests: number;
  operatorCreateRequestsEnabled?: boolean;
  workflowDefinition: WorkflowDoc;
  workflowStatus: {
    healthy: boolean;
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

export type Modal =
  | null
  | "request-details"
  | "issues"
  | "runtime"
  | "block"
  | "create-request";
