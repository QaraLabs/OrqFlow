export const REQUEST_STATUSES = [
  "active",
  "completed",
  "cancelled",
  "failed",
  "incident_restartable",
] as const;

export type RequestStatus = (typeof REQUEST_STATUSES)[number];

export const BLOCK_STATUSES = [
  "active",
  "waiting",
  "completed",
  "cancelled",
] as const;

export type BlockStatus = (typeof BLOCK_STATUSES)[number];

export const EXECUTION_STATUSES = [
  "active",
  "waiting",
  "completed",
  "incident",
  "cancelled",
  "killed",
] as const;

export type ExecutionStatus = (typeof EXECUTION_STATUSES)[number];

export const LIVE_EXECUTION_STATUSES = ["active", "waiting"] as const;
export const LIVE_BLOCK_STATUSES = ["active", "waiting"] as const;
export const TERMINAL_REQUEST_STATUSES = [
  "completed",
  "cancelled",
  "failed",
] as const;

export function isLiveExecutionStatus(status: ExecutionStatus) {
  return LIVE_EXECUTION_STATUSES.includes(
    status as (typeof LIVE_EXECUTION_STATUSES)[number],
  );
}

export function isLiveBlockStatus(status: BlockStatus) {
  return LIVE_BLOCK_STATUSES.includes(
    status as (typeof LIVE_BLOCK_STATUSES)[number],
  );
}

export function isTerminalRequestStatus(status: RequestStatus) {
  return TERMINAL_REQUEST_STATUSES.includes(
    status as (typeof TERMINAL_REQUEST_STATUSES)[number],
  );
}
