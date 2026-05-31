import type { WorkflowBlock } from "./types";

export const BLOCK_KINDS = [
  "start",
  "default",
  "task",
  "service",
  "receive",
  "wait",
  "choose",
  "fork",
  "join",
  "race",
  "repeat",
  "exclusive_gateway",
  "loop_gateway",
  "parallel_gateway",
  "inclusive_gateway",
  "timer",
  "subprocess",
  "end",
  "kill",
  "finish",
] as const;

export type BlockKind = (typeof BLOCK_KINDS)[number];

type BlockKindMetadata = {
  label: string;
  marker: string;
  compact: boolean;
  gateway: boolean;
  event: boolean;
  topicLabel: string;
};

export const BLOCK_KIND_METADATA = {
  start: {
    label: "Start",
    marker: "",
    compact: true,
    gateway: false,
    event: true,
    topicLabel: "topic",
  },
  default: {
    label: "Default",
    marker: "",
    compact: false,
    gateway: false,
    event: false,
    topicLabel: "topic",
  },
  task: {
    label: "Task",
    marker: "",
    compact: false,
    gateway: false,
    event: false,
    topicLabel: "topic",
  },
  service: {
    label: "Cube",
    marker: "",
    compact: false,
    gateway: false,
    event: false,
    topicLabel: "topic",
  },
  receive: {
    label: "Receiver",
    marker: "",
    compact: false,
    gateway: false,
    event: false,
    topicLabel: "message",
  },
  wait: {
    label: "Wait",
    marker: "T",
    compact: true,
    gateway: false,
    event: true,
    topicLabel: "topic",
  },
  choose: {
    label: "Choose",
    marker: "?",
    compact: true,
    gateway: true,
    event: false,
    topicLabel: "topic",
  },
  fork: {
    label: "Fork",
    marker: "+",
    compact: true,
    gateway: true,
    event: false,
    topicLabel: "topic",
  },
  join: {
    label: "Join",
    marker: "JOIN",
    compact: true,
    gateway: true,
    event: false,
    topicLabel: "topic",
  },
  race: {
    label: "Race",
    marker: "1ST",
    compact: true,
    gateway: true,
    event: false,
    topicLabel: "topic",
  },
  repeat: {
    label: "Repeat",
    marker: "LOOP",
    compact: true,
    gateway: true,
    event: false,
    topicLabel: "topic",
  },
  exclusive_gateway: {
    label: "Exclusive Gateway",
    marker: "X",
    compact: true,
    gateway: true,
    event: false,
    topicLabel: "topic",
  },
  loop_gateway: {
    label: "Loop Gateway",
    marker: "LOOP",
    compact: true,
    gateway: true,
    event: false,
    topicLabel: "topic",
  },
  parallel_gateway: {
    label: "Parallel Gateway",
    marker: "+",
    compact: true,
    gateway: true,
    event: false,
    topicLabel: "topic",
  },
  inclusive_gateway: {
    label: "Inclusive Gateway",
    marker: "O",
    compact: true,
    gateway: true,
    event: false,
    topicLabel: "topic",
  },
  timer: {
    label: "Timer",
    marker: "T",
    compact: true,
    gateway: false,
    event: true,
    topicLabel: "topic",
  },
  subprocess: {
    label: "Subprocess",
    marker: "",
    compact: false,
    gateway: false,
    event: false,
    topicLabel: "topic",
  },
  end: {
    label: "End",
    marker: "END",
    compact: true,
    gateway: false,
    event: true,
    topicLabel: "topic",
  },
  kill: {
    label: "Kill",
    marker: "X",
    compact: true,
    gateway: false,
    event: true,
    topicLabel: "topic",
  },
  finish: {
    label: "Finish",
    marker: "END",
    compact: true,
    gateway: false,
    event: true,
    topicLabel: "topic",
  },
} satisfies Record<BlockKind, BlockKindMetadata>;

export function blockKindMetadata(kind: WorkflowBlock["kind"]) {
  return BLOCK_KIND_METADATA[kind as BlockKind] as
    | BlockKindMetadata
    | undefined;
}

export function blockKindLabel(kind: WorkflowBlock["kind"]) {
  return blockKindMetadata(kind)?.label ?? kind;
}

export function blockMarker(kind: WorkflowBlock["kind"]) {
  return blockKindMetadata(kind)?.marker ?? "";
}

export function blockTopicLabel(kind: WorkflowBlock["kind"]) {
  return blockKindMetadata(kind)?.topicLabel ?? "topic";
}

export function isCompactBlockKind(kind: WorkflowBlock["kind"]) {
  return Boolean(blockKindMetadata(kind)?.compact);
}

export function isGatewayBlockKind(kind: WorkflowBlock["kind"]) {
  return Boolean(blockKindMetadata(kind)?.gateway);
}

export function isEventBlockKind(kind: WorkflowBlock["kind"]) {
  return Boolean(blockKindMetadata(kind)?.event);
}
