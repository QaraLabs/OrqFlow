import { ClipboardList, EyeOff, ListFilter, Square } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { ScrollArea } from "@/components/ui/scroll-area";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";
import { Tabs, TabsList, TabsTrigger } from "@/components/ui/tabs";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import { cn } from "@/lib/utils";

import type { FlowToken } from "./flow-canvas";
import type { RequestCounts, RequestTab } from "./operator-state";
import type { Request, WorkflowDoc } from "./types";

import { RuntimeFlowCanvas } from "./flow-canvas";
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

export function FlowPanel(props: {
  workflow?: WorkflowDoc;
  tokens: FlowToken[];
  now?: string;
  isWorkbenchOpen: boolean;
  requestSidebar: RequestWorkbenchProps;
  onSelectBlock: (blockId: string) => void;
  onShowWorkbench: () => void;
}) {
  return (
    <Card className="h-full min-h-0 gap-0 overflow-hidden py-0">
      <div className="relative min-h-0 flex-1">
        <RuntimeFlowCanvas
          framed={false}
          blocks={props.workflow?.blocks ?? []}
          tokens={props.tokens}
          now={props.now}
          onSelectBlock={props.onSelectBlock}
        />
      </div>

      {props.isWorkbenchOpen ? (
        <RequestWorkbench
          embedded
          className="m-0 shrink-0 border-t"
          {...props.requestSidebar}
        />
      ) : (
        <div className="shrink-0 border-t bg-card/95 px-3 py-1.5">
          <Button
            size="sm"
            variant="ghost"
            className="h-7 w-full justify-center gap-2 text-xs text-muted-foreground hover:text-foreground"
            onClick={props.onShowWorkbench}
          >
            <ClipboardList className="h-3.5 w-3.5" />
            Process instances hidden
          </Button>
        </div>
      )}
    </Card>
  );
}

type RequestWorkbenchProps = {
  className?: string;
  embedded?: boolean;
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
};

function RequestWorkbench(props: RequestWorkbenchProps) {
  const tabs: { id: RequestTab; label: string }[] = [
    { id: "active", label: "Active" },
    { id: "incidents", label: "Incidents" },
    { id: "history", label: "History" },
  ];
  const { height, startResize } = useVerticalResize({
    defaultHeight: 256,
    minHeight: 192,
    maxHeight: 720,
  });

  return (
    <Card
      className={cn(
        "gap-0 overflow-hidden rounded-md border-border bg-card/95 py-0 text-card-foreground shadow-sm",
        props.embedded &&
          "rounded-none border-x-0 border-b-0 bg-transparent shadow-none",
        props.className,
      )}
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
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border px-4 py-2">
          <div className="flex min-w-0 items-center">
            <div className="min-w-0">
              <h1 className="truncate text-base font-semibold tracking-tight">
                Process Instances
              </h1>
              <p className="truncate text-xs text-muted-foreground">
                Live tokens, incidents, and completed request history.
              </p>
            </div>
          </div>
          <Tabs
            value={props.activeTab}
            onValueChange={(value) => props.onChangeTab(value as RequestTab)}
          >
            <TabsList className="h-8">
              {tabs.map((tab) => (
                <TabsTrigger key={tab.id} value={tab.id} className="gap-2">
                  {tab.label}
                  <span className="font-mono text-[11px] text-muted-foreground tabular-nums">
                    {props.counts[tab.id]}
                  </span>
                </TabsTrigger>
              ))}
            </TabsList>
          </Tabs>
          <div className="flex items-center gap-2">
            <Tooltip>
              <TooltipTrigger asChild>
                <Button
                  size="icon"
                  variant="secondary"
                  aria-label="Hide process instances"
                  onClick={props.onHide}
                >
                  <EyeOff className="h-4 w-4" />
                </Button>
              </TooltipTrigger>
              <TooltipContent>Hide workbench</TooltipContent>
            </Tooltip>
          </div>
        </div>

        <div className="grid gap-2 border-b border-border bg-muted/25 px-4 py-2 md:grid-cols-[minmax(0,1fr)_minmax(0,1fr)_auto]">
          <label className="min-w-0 space-y-0.5 text-xs font-medium text-muted-foreground">
            <span className="flex items-center gap-1.5">
              <ListFilter className="h-3.5 w-3.5" />
              Request Search
            </span>
            <Input
              className="h-8"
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
          <label className="min-w-0 space-y-0.5 text-xs font-medium text-muted-foreground">
            <span className="flex items-center gap-1.5">
              <Square className="h-3.5 w-3.5" />
              Execution Search
            </span>
            <Input
              className="h-8"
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
            <span className="rounded-md border border-border bg-background px-3 py-1.5 font-mono tabular-nums">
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
      <div className="space-y-2 p-4">
        {Array.from({ length: 5 }).map((_, index) => (
          <Skeleton key={index} className="h-10 w-full" />
        ))}
      </div>
    );
  }
  if (props.requests.length === 0) {
    return (
      <div className="p-4">
        <Empty text="No requests match filters." />
      </div>
    );
  }

  return (
    <ScrollArea className="min-h-0 flex-1">
      <div className="px-4">
        <Table className="min-w-[980px]">
          <TableHeader className="sticky top-0 z-10 bg-card/95 backdrop-blur">
            <TableRow>
              <TableHead className="w-36">State</TableHead>
              <TableHead>ID</TableHead>
              <TableHead>Current Step</TableHead>
              <TableHead>Version</TableHead>
              <TableHead>Start Time</TableHead>
              <TableHead>Updated</TableHead>
              <TableHead>Business Key</TableHead>
              <TableHead className="text-right">Action</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {props.requests.map((request) => (
              <TableRow
                key={request.requestId}
                className="group transition-colors hover:bg-accent/55"
              >
                <TableCell>
                  <RequestStateBadge request={request} />
                </TableCell>
                <TableCell
                  className="min-w-0 pr-4 font-mono text-xs font-medium text-primary"
                  translate="no"
                >
                  <CopyableText
                    value={request.requestId}
                    className="max-w-[18rem]"
                    buttonClassName="w-full font-mono text-xs font-medium text-primary"
                  />
                </TableCell>
                <TableCell
                  className="pr-4 text-muted-foreground"
                  translate="no"
                >
                  <span className="block max-w-[14rem] truncate">
                    {currentStep(request)}
                  </span>
                </TableCell>
                <TableCell className="pr-4 font-mono text-xs text-muted-foreground tabular-nums">
                  <CopyableText
                    value={request.workflowCommitHash}
                    displayValue={request.workflowCommitHash}
                    shortValue={displayWorkflowVersion(request)}
                    expandable
                    className="max-w-[18rem]"
                    buttonClassName="w-full font-mono text-xs text-muted-foreground tabular-nums"
                  />
                </TableCell>
                <TableCell className="pr-4 font-mono text-xs text-muted-foreground tabular-nums">
                  {formatDateTime(request.createdAt)}
                </TableCell>
                <TableCell className="pr-4 font-mono text-xs text-muted-foreground tabular-nums">
                  {formatDateTime(request.updatedAt)}
                </TableCell>
                <TableCell
                  className="pr-4 text-muted-foreground"
                  translate="no"
                >
                  <CopyableText
                    value={businessKey(request)}
                    className="max-w-[12rem]"
                    buttonClassName="w-full"
                  />
                </TableCell>
                <TableCell className="text-right">
                  <Button
                    size="sm"
                    variant="ghost"
                    aria-label={`Open request ${request.requestId}`}
                    onClick={() => props.onOpenDetails(request.requestId)}
                  >
                    Open
                  </Button>
                </TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
      </div>
    </ScrollArea>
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
    <div className="flex flex-wrap items-center justify-between gap-3 border-t border-border bg-muted/20 px-4 py-3 text-sm text-muted-foreground">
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
        <span className="rounded-md border border-border bg-background px-3 py-1.5 font-mono text-xs tabular-nums">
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
