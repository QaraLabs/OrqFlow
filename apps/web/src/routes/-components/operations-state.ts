import type { WorkflowOverview } from "@/lib/api/operations";

import type { FlowToken } from "./flow-canvas";
import type { Execution, RequestEvent } from "./types";

export function overviewTokens(overview?: WorkflowOverview): FlowToken[] {
  return (overview?.activity ?? []).flatMap((activity) => {
    const result: FlowToken[] = [];
    for (const [status, count] of [
      ["active", activity.active],
      ["waiting", activity.waiting],
      ["incident", activity.incidents],
    ] as const) {
      if (count > 0)
        result.push({
          requestId: "",
          executionId: `${activity.blockId}:${status}`,
          blockId: activity.blockId,
          status,
          tone: status === "incident" ? "incident" : "active",
          updatedAt: "",
          count,
        });
    }
    return result;
  });
}

export function executionDepth(
  execution: Execution,
  executions: Execution[],
): number {
  const seen = new Set([execution.executionId]);
  let parent = execution.parentExecutionId;
  let depth = 0;
  while (parent && !seen.has(parent)) {
    seen.add(parent);
    const item = executions.find(
      (candidate) => candidate.executionId === parent,
    );
    if (!item) break;
    depth++;
    parent = item.parentExecutionId;
  }
  return depth;
}

export function filterEvents(
  events: RequestEvent[],
  executionId: string,
  search: string,
) {
  const needle = search.trim().toLowerCase();
  return events.filter(
    (event) =>
      (!executionId || event.executionId === executionId) &&
      (!needle ||
        `${event.type} ${event.message} ${event.executionId ?? ""}`
          .toLowerCase()
          .includes(needle)),
  );
}

export function parseMapping(source: string): Record<string, string> {
  const value: unknown = JSON.parse(source);
  if (
    !value ||
    typeof value !== "object" ||
    Array.isArray(value) ||
    Object.entries(value).some(
      ([key, item]) => !key.trim() || typeof item !== "string" || !item.trim(),
    )
  )
    throw new Error(
      "Mappings must be a JSON object of source node IDs to target node IDs.",
    );
  return value as Record<string, string>;
}
