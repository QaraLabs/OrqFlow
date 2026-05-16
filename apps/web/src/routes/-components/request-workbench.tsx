import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { cn } from "@/lib/utils";

import type { RequestCounts, RequestTab } from "./operator-state";
import type { Request } from "./types";

import {
  CopyableText,
  Empty,
  RequestStateBadge,
  useVerticalResize,
} from "./operator-components";
import {
  businessKey,
  currentStep,
  displayWorkflowVersion,
  formatDateTime,
} from "./operator-state";

export function FloatingToolbar(props: {
  open: boolean;
  workflowCommitHashFilter: string;
  workflowCommitHashOptions: string[];
  onToggleOpen: () => void;
  onChangeWorkflowCommitHash: (commitHash: string) => void;
  formatWorkflowCommitHash: (commitHash: string) => string;
}) {
  if (!props.open) {
    return (
      <button
        type="button"
        className="absolute top-5 left-5 z-10 rounded-lg border border-border bg-card/95 px-4 py-3 text-sm font-medium text-card-foreground shadow-lg backdrop-blur transition-colors hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
        onClick={props.onToggleOpen}
      >
        Workflow Commit
      </button>
    );
  }
  return (
    <div className="absolute top-5 left-5 z-10 w-[min(22rem,calc(100vw-2.5rem))] rounded-lg border border-border bg-card/95 p-3 text-card-foreground shadow-lg backdrop-blur">
      <div className="flex items-center justify-between gap-3">
        <label
          htmlFor="canvas-workflow-commit"
          className="text-xs font-medium text-muted-foreground"
        >
          Workflow Commit
        </label>
        <Button size="sm" variant="ghost" onClick={props.onToggleOpen}>
          Hide
        </Button>
      </div>
      <select
        id="canvas-workflow-commit"
        name="canvas-workflow-commit"
        aria-label="Filter by workflow commit"
        className="mt-1.5 flex h-10 w-full rounded-md border border-input bg-background px-3 py-2 font-mono text-sm text-foreground ring-offset-background focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:outline-none"
        value={props.workflowCommitHashFilter}
        disabled={props.workflowCommitHashOptions.length === 0}
        onChange={(event) =>
          props.onChangeWorkflowCommitHash(event.target.value)
        }
      >
        {props.workflowCommitHashOptions.map((commitHash) => (
          <option key={commitHash} value={commitHash}>
            {props.formatWorkflowCommitHash(commitHash)}
          </option>
        ))}
        {props.workflowCommitHashOptions.length === 0 ? (
          <option value="all">No commits</option>
        ) : null}
      </select>
    </div>
  );
}

export function WorkbenchToggle(props: { total: number; onOpen: () => void }) {
  return (
    <button
      type="button"
      className="absolute bottom-5 left-5 z-10 flex items-center gap-3 rounded-lg border border-border bg-card/95 px-4 py-3 text-sm font-medium text-card-foreground shadow-lg backdrop-blur transition-colors hover:bg-muted focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none"
      onClick={props.onOpen}
    >
      <span>Process Instances</span>
      <span className="rounded-full border border-border bg-background px-2 py-0.5 font-mono text-xs text-muted-foreground tabular-nums">
        {props.total}
      </span>
    </button>
  );
}

export function RequestWorkbench(props: {
  activeTab: RequestTab;
  counts: RequestCounts;
  requests: Request[];
  isLoading: boolean;
  total: number;
  page: number;
  pageSize: number;
  requestFilter: string;
  executionFilter: string;
  onChangeTab: (tab: RequestTab) => void;
  onChangeRequestFilter: (value: string) => void;
  onChangeExecutionFilter: (value: string) => void;
  onChangePage: (page: number) => void;
  onOpenDetails: (requestId: string) => void;
  onHide: () => void;
}) {
  const tabs: { id: RequestTab; label: string }[] = [
    { id: "active", label: "Active" },
    { id: "incidents", label: "Incidents" },
    { id: "history", label: "History" },
  ];
  const { height, startResize } = useVerticalResize({
    defaultHeight: 420,
    minHeight: 280,
    maxHeight: 820,
  });

  return (
    <Card
      className="mx-3 mb-3 overflow-hidden rounded-lg border-border bg-card/95 text-card-foreground shadow-lg shadow-background/10 backdrop-blur"
      style={{ height: `${height}px` }}
    >
      <div className="flex h-full flex-col">
        <button
          type="button"
          aria-label="Resize process instances"
          className="group relative block h-3 w-full shrink-0 cursor-row-resize border-b border-border/70 bg-muted/20"
          onPointerDown={startResize}
        >
          <span className="absolute inset-x-0 top-1/2 mx-auto h-1 w-16 -translate-y-1/2 rounded-full bg-border transition-colors group-hover:bg-muted-foreground" />
        </button>
        <div className="border-b border-border px-5 py-4">
          <div className="flex flex-wrap items-center justify-between gap-4">
            <div className="min-w-0">
              <h1 className="text-lg font-semibold tracking-tight text-pretty">
                Process Instances
              </h1>
              <p className="mt-1 text-sm text-muted-foreground">
                Inspect live tokens, incidents, and completed request history.
              </p>
            </div>
            <div className="flex rounded-xl border border-border bg-muted/60 p-1">
              {tabs.map((tab) => (
                <button
                  key={tab.id}
                  type="button"
                  aria-pressed={props.activeTab === tab.id}
                  className={cn(
                    "rounded-lg px-3 py-2 text-sm font-medium transition-colors hover:bg-background hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:outline-none",
                    props.activeTab === tab.id
                      ? "bg-background text-foreground shadow-sm"
                      : "text-muted-foreground",
                  )}
                  onClick={() => props.onChangeTab(tab.id)}
                >
                  {tab.label}
                  <span className="ml-2 font-mono text-xs text-muted-foreground tabular-nums">
                    {props.counts[tab.id]}
                  </span>
                </button>
              ))}
            </div>
            <div className="flex items-center gap-2">
              <Button size="sm" variant="secondary" onClick={props.onHide}>
                Hide
              </Button>
            </div>
          </div>
        </div>

        <div className="grid gap-3 border-b border-border bg-muted/25 px-5 py-3 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto]">
          <label className="min-w-0 space-y-1.5 text-xs font-medium text-muted-foreground">
            Request Search
            <Input
              name="request-search"
              autoComplete="off"
              aria-label="Filter by request id, customer, or status"
              placeholder="e.g. request id, customer, status..."
              value={props.requestFilter}
              onChange={(event) =>
                props.onChangeRequestFilter(event.target.value)
              }
            />
          </label>
          <label className="min-w-0 space-y-1.5 text-xs font-medium text-muted-foreground">
            Execution Search
            <Input
              name="execution-search"
              autoComplete="off"
              aria-label="Filter by execution id or current step"
              placeholder="e.g. execution id or current step..."
              value={props.executionFilter}
              onChange={(event) =>
                props.onChangeExecutionFilter(event.target.value)
              }
            />
          </label>
          <div className="flex items-end justify-end text-sm font-medium text-muted-foreground">
            <span className="rounded-full border border-border bg-background px-3 py-2 font-mono tabular-nums">
              {props.total} rows
            </span>
          </div>
        </div>

        <RequestTable
          requests={props.requests}
          isLoading={props.isLoading}
          onOpenDetails={props.onOpenDetails}
        />
        <PaginationBar
          page={props.page}
          pageSize={props.pageSize}
          total={props.total}
          onChangePage={props.onChangePage}
        />
      </div>
    </Card>
  );
}

function RequestTable(props: {
  requests: Request[];
  isLoading: boolean;
  onOpenDetails: (requestId: string) => void;
}) {
  if (props.isLoading) {
    return (
      <div className="p-6">
        <Empty text="Loading requests." />
      </div>
    );
  }
  if (props.requests.length === 0) {
    return (
      <div className="p-6">
        <Empty text="No requests match filters." />
      </div>
    );
  }

  return (
    <div className="min-h-0 flex-1 overflow-auto px-5">
      <table className="w-full min-w-[980px] border-separate border-spacing-0 text-left text-sm">
        <thead className="sticky top-0 z-10 bg-card/95 backdrop-blur">
          <tr className="text-xs tracking-[0.16em] text-muted-foreground uppercase">
            <th className="w-36 border-b border-border py-3 font-semibold">
              State
            </th>
            <th className="border-b border-border py-3 font-semibold">ID</th>
            <th className="border-b border-border py-3 font-semibold">
              Current Step
            </th>
            <th className="border-b border-border py-3 font-semibold">
              Version
            </th>
            <th className="border-b border-border py-3 font-semibold">
              Start Time
            </th>
            <th className="border-b border-border py-3 font-semibold">
              Updated
            </th>
            <th className="border-b border-border py-3 font-semibold">
              Business Key
            </th>
            <th className="border-b border-border py-3 text-right font-semibold">
              Action
            </th>
          </tr>
        </thead>
        <tbody>
          {props.requests.map((request) => (
            <tr
              key={request.requestId}
              className="group transition-colors hover:bg-accent/55"
            >
              <td className="border-b border-border py-3">
                <RequestStateBadge request={request} />
              </td>
              <td
                className="min-w-0 border-b border-border py-3 pr-4 font-mono text-xs font-medium text-primary"
                translate="no"
              >
                <CopyableText
                  value={request.requestId}
                  className="max-w-[18rem]"
                  buttonClassName="w-full font-mono text-xs font-medium text-primary"
                />
              </td>
              <td
                className="border-b border-border py-3 pr-4 text-muted-foreground"
                translate="no"
              >
                <span className="block max-w-[14rem] truncate">
                  {currentStep(request)}
                </span>
              </td>
              <td className="border-b border-border py-3 pr-4 font-mono text-xs text-muted-foreground tabular-nums">
                <CopyableText
                  value={request.workflowCommitHash}
                  displayValue={request.workflowCommitHash}
                  shortValue={displayWorkflowVersion(request)}
                  expandable
                  className="max-w-[18rem]"
                  buttonClassName="w-full font-mono text-xs text-muted-foreground tabular-nums"
                />
              </td>
              <td className="border-b border-border py-3 pr-4 font-mono text-xs text-muted-foreground tabular-nums">
                {formatDateTime(request.createdAt)}
              </td>
              <td className="border-b border-border py-3 pr-4 font-mono text-xs text-muted-foreground tabular-nums">
                {formatDateTime(request.updatedAt)}
              </td>
              <td
                className="border-b border-border py-3 pr-4 text-muted-foreground"
                translate="no"
              >
                <CopyableText
                  value={businessKey(request)}
                  className="max-w-[12rem]"
                  buttonClassName="w-full"
                />
              </td>
              <td className="border-b border-border py-3 text-right">
                <Button
                  size="sm"
                  variant="ghost"
                  aria-label={`Open request ${request.requestId}`}
                  onClick={() => props.onOpenDetails(request.requestId)}
                >
                  Open
                </Button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}

function PaginationBar(props: {
  page: number;
  pageSize: number;
  total: number;
  onChangePage: (page: number) => void;
}) {
  const totalPages = Math.max(1, Math.ceil(props.total / props.pageSize));
  if (totalPages <= 1) {
    return null;
  }
  const start = (props.page - 1) * props.pageSize + 1;
  const end = Math.min(props.total, props.page * props.pageSize);
  return (
    <div className="flex flex-wrap items-center justify-between gap-3 border-t border-border bg-muted/20 px-5 py-3 text-sm text-muted-foreground">
      <span className="font-mono tabular-nums">
        {start}-{end} of {props.total}
      </span>
      <div className="flex items-center gap-2">
        <Button
          size="sm"
          variant="secondary"
          disabled={props.page <= 1}
          onClick={() => props.onChangePage(props.page - 1)}
        >
          Previous
        </Button>
        <span className="rounded-full border border-border bg-background px-3 py-1.5 font-mono text-xs tabular-nums">
          Page {props.page} of {totalPages}
        </span>
        <Button
          size="sm"
          variant="secondary"
          disabled={props.page >= totalPages}
          onClick={() => props.onChangePage(props.page + 1)}
        >
          Next
        </Button>
      </div>
    </div>
  );
}
