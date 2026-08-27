import { ListFilter } from "lucide-react";

import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Field, FieldLabel } from "@/components/ui/field";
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

import type { FlowToken } from "./flow-canvas";
import type { RequestCounts, RequestTab } from "./operator-state";
import type { Request, WorkflowDoc } from "./types";

import { RuntimeFlowCanvas } from "./flow-canvas";
import { CopyableText, Empty, RequestStateBadge } from "./operator-components";
import { businessKey, currentStep, formatDateTime } from "./operator-state";

export function FlowPanel(props: {
  workflow?: WorkflowDoc;
  tokens: FlowToken[];
  now?: string;
  requests: RequestListProps;
  onSelectBlock: (blockId: string) => void;
}) {
  return (
    <div className="grid h-full min-h-0 grid-rows-[minmax(0,1fr)_auto] gap-3">
      <Card className="relative min-h-0 overflow-hidden py-0">
        <RuntimeFlowCanvas
          framed={false}
          blocks={props.workflow?.blocks ?? []}
          scopes={props.workflow?.scopes}
          tokens={props.tokens}
          now={props.now}
          onSelectBlock={props.onSelectBlock}
        />
      </Card>
      <RequestList {...props.requests} />
    </div>
  );
}

type RequestListProps = {
  activeTab: RequestTab;
  counts: RequestCounts;
  requests: Request[];
  isLoading: boolean;
  total: number;
  page: number;
  pageSize: number;
  requestFilter: string;
  onChangeTab: (tab: RequestTab) => void;
  onChangeRequestFilter: (value: string) => void;
  onChangePage: (page: number) => void;
  onOpenDetails: (requestId: string) => void;
};

export function RequestList(props: RequestListProps) {
  const tabs: { id: RequestTab; label: string }[] = [
    { id: "active", label: "Active" },
    { id: "incidents", label: "Incidents" },
    { id: "history", label: "History" },
  ];

  return (
    <Card className="flex max-h-[36svh] flex-col gap-0 overflow-hidden py-0">
      <div className="flex flex-wrap items-center justify-between gap-3 border-b px-4 py-3">
        <div className="min-w-0">
          <h2 className="truncate text-sm font-semibold tracking-tight">
            Requests
          </h2>
          <p className="truncate text-xs text-muted-foreground">
            Selected workflow · {props.total} rows
          </p>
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
        <Field className="w-full max-w-xs">
          <FieldLabel htmlFor="request-search" className="sr-only">
            Request Search
          </FieldLabel>
          <div className="relative">
            <ListFilter className="pointer-events-none absolute top-1/2 left-2.5 h-3.5 w-3.5 -translate-y-1/2 text-muted-foreground" />
            <Input
              id="request-search"
              className="h-8 pl-8"
              name="request-search"
              autoComplete="off"
              aria-label="Filter by request id, customer, or status"
              placeholder="Search requests..."
              value={props.requestFilter}
              onChange={(event) =>
                props.onChangeRequestFilter(event.target.value)
              }
            />
          </div>
        </Field>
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
        {Array.from({ length: 4 }).map((_, index) => (
          <Skeleton key={index} className="h-9 w-full" />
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
        <Table className="min-w-[760px]">
          <TableHeader className="sticky top-0 z-10 bg-card/95 backdrop-blur">
            <TableRow>
              <TableHead className="w-32">State</TableHead>
              <TableHead>ID</TableHead>
              <TableHead>Current Step</TableHead>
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
                    className="max-w-[14rem]"
                    buttonClassName="w-full font-mono text-xs font-medium text-primary"
                  />
                </TableCell>
                <TableCell
                  className="pr-4 text-muted-foreground"
                  translate="no"
                >
                  <span className="block max-w-[12rem] truncate">
                    {currentStep(request)}
                  </span>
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
                    className="max-w-[10rem]"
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
    <div className="flex flex-wrap items-center justify-between gap-3 border-t bg-muted/20 px-4 py-2 text-xs text-muted-foreground">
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
        <span className="rounded-md border bg-background px-3 py-1.5 font-mono tabular-nums">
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
