import type { CSSProperties, ReactNode } from "react";

import { Link } from "@tanstack/react-router";
import {
  Activity,
  ClipboardList,
  EyeOff,
  FileJson,
  History,
  ListFilter,
  MessageSquareText,
  Plus,
  RefreshCcw,
  Square,
  XCircle,
} from "lucide-react";
import { useDeferredValue, useEffect, useMemo, useState } from "react";

import { ThemeToggle } from "@/components/theme-toggle";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogHeader,
  DialogTitle,
} from "@/components/ui/dialog";
import { Input } from "@/components/ui/input";
import { ScrollArea } from "@/components/ui/scroll-area";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Separator } from "@/components/ui/separator";
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarInset,
  SidebarMenu,
  SidebarMenuBadge,
  SidebarMenuButton,
  SidebarMenuItem,
  SidebarProvider,
  SidebarTrigger,
} from "@/components/ui/sidebar";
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
import { Textarea } from "@/components/ui/textarea";
import {
  Tooltip,
  TooltipContent,
  TooltipTrigger,
} from "@/components/ui/tooltip";
import {
  REQUEST_PAGE_SIZE,
  useCreateOperatorRequestMutation,
  useOperatorActionMutation,
  useRequestDetailsQuery,
  useRequestMessageMutation,
  useRequestsPageQuery,
  useRequestsQuery,
  useRuntimeQuery,
} from "@/lib/api/operator";
import { cn } from "@/lib/utils";

import type { FlowToken } from "./flow-canvas";
import type {
  Modal,
  Request,
  RequestEvent,
  RuntimeSummary,
  WorkflowBlock,
} from "./types";

import { FlowCanvas } from "./flow-canvas";

type RequestTab = "active" | "incidents" | "history";
type RequestCounts = Record<RequestTab, number>;
type OperatorView = "instances" | "runtime";

export function ConsolePage(props: { view?: OperatorView } = {}) {
  const view = props.view ?? "instances";
  const [requestFilter, setRequestFilter] = useState("");
  const [executionFilter, setExecutionFilter] = useState("");
  const [requestTab, setRequestTab] = useState<RequestTab>("active");
  const [workflowCommitHashFilter, setWorkflowCommitHashFilter] = useState("");
  const [isWorkbenchOpen, setIsWorkbenchOpen] = useState(true);
  const [requestPage, setRequestPage] = useState(1);
  const [detailRequestId, setDetailRequestId] = useState("");
  const [selectedBlockId, setSelectedBlockId] = useState("");
  const [modal, setModal] = useState<Modal>(null);
  const [createRequestBody, setCreateRequestBody] = useState("{}");
  const [createRequestError, setCreateRequestError] = useState("");
  const requestFilterDeferred = useDeferredValue(requestFilter);
  const executionFilterDeferred = useDeferredValue(executionFilter);

  const runtime = useRuntimeQuery();
  const requests = useRequestsQuery();
  const allRequests = useMemo(() => requests.data ?? [], [requests.data]);
  const commitOptions = useMemo(
    () => buildWorkflowCommitOptions(allRequests, runtime.data),
    [allRequests, runtime.data],
  );
  useEffect(() => {
    if (workflowCommitHashFilter === "" && commitOptions.length > 0) {
      setWorkflowCommitHashFilter(commitOptions[0]);
    }
  }, [commitOptions, workflowCommitHashFilter]);
  const effectiveWorkflowCommitHashFilter =
    workflowCommitHashFilter || commitOptions[0] || "all";
  const pagedRequests = useRequestsPageQuery({
    tab: requestTab,
    workflowCommitHash: effectiveWorkflowCommitHashFilter,
    requestSearch: requestFilterDeferred,
    executionSearch: executionFilterDeferred,
    page: requestPage,
    pageSize: REQUEST_PAGE_SIZE,
  });
  const requestDetails = useRequestDetailsQuery(detailRequestId);

  const scopedRequests = useMemo(
    () =>
      filterRequestsByWorkflowCommitHash(
        allRequests,
        effectiveWorkflowCommitHashFilter,
      ),
    [allRequests, effectiveWorkflowCommitHashFilter],
  );
  const workflow = runtime.data?.workflowDefinition;
  const requestExample = useMemo(
    () => formatJSON(workflow?.entry?.example ?? {}),
    [workflow],
  );
  const selectedBlock = workflow?.blocks.find(
    (block) => block.id === selectedBlockId,
  );
  const detailRequest =
    requestDetails.data ??
    allRequests.find((request) => request.requestId === detailRequestId);

  const tokens = useMemo(
    () => buildFlowTokens(scopedRequests),
    [scopedRequests],
  );
  const counts = useMemo(
    () => buildRequestCounts(scopedRequests),
    [scopedRequests],
  );
  const visibleRequests = pagedRequests.data?.items ?? [];

  useEffect(() => {
    if (modal !== "create-request") {
      setCreateRequestBody(requestExample);
      setCreateRequestError("");
    }
  }, [modal, requestExample]);

  const operatorAction = useOperatorActionMutation(detailRequestId);

  const receiveMessage = useRequestMessageMutation(detailRequestId);

  const createRequest = useCreateOperatorRequestMutation({
    onSuccess: (request) => {
      setRequestTab("active");
      setRequestPage(1);
      setCreateRequestError("");
      openRequestDetails(request.requestId);
    },
    onError: (error) => {
      setCreateRequestError(
        error instanceof Error ? error.message : "failed to create request",
      );
    },
  });

  function openRequestDetails(requestId: string) {
    setDetailRequestId(requestId);
    setModal("request-details");
  }

  function closeRequestDetails() {
    setModal(null);
    setDetailRequestId("");
  }

  function submitCreateRequest() {
    setCreateRequestError("");
    let payload: unknown;
    try {
      payload = JSON.parse(createRequestBody);
    } catch (error) {
      setCreateRequestError(
        error instanceof Error ? error.message : "invalid JSON payload",
      );
      return;
    }
    createRequest.mutate(payload);
  }

  const openCreateRequest = () => {
    setCreateRequestBody(requestExample);
    setCreateRequestError("");
    setModal("create-request");
  };

  return (
    <SidebarProvider
      style={
        {
          "--sidebar-width": "18rem",
          "--header-height": "3.25rem",
        } as CSSProperties
      }
    >
      <OperatorSidebar
        runtime={runtime.data}
        counts={counts}
        activeCommitHash={effectiveWorkflowCommitHashFilter}
        commitOptions={commitOptions}
        canCreateRequest={Boolean(runtime.data?.operatorCreateRequestsEnabled)}
        activeView={view}
        onChangeWorkflowCommitHash={(value) => {
          setWorkflowCommitHashFilter(value);
          setRequestPage(1);
        }}
        onOpenCreateRequest={openCreateRequest}
      />
      <SidebarInset className="h-svh overflow-hidden">
        <ConsoleHeader
          runtime={runtime.data}
          activeCommitHash={effectiveWorkflowCommitHashFilter}
          isRefreshing={runtime.isFetching || pagedRequests.isFetching}
        />
        <main className="@container/main min-h-0 flex-1 overflow-auto bg-muted/20">
          <div className="flex flex-col gap-3 p-3 lg:p-4">
            {view === "instances" ? (
              <>
                <Card className="gap-0 overflow-hidden py-0">
                  <div className="relative h-[30rem]">
                    <FlowCanvas
                      framed={false}
                      blocks={workflow?.blocks ?? []}
                      tokens={tokens}
                      now={runtime.data?.system.now}
                      onSelectBlock={(blockId) => {
                        setSelectedBlockId(blockId);
                        setModal("block");
                      }}
                    />
                  </div>

                  {isWorkbenchOpen ? (
                    <RequestWorkbench
                      embedded
                      className="m-0 h-[16rem] border-t"
                      activeTab={requestTab}
                      counts={counts}
                      requests={visibleRequests}
                      isLoading={pagedRequests.isLoading}
                      total={pagedRequests.data?.total ?? 0}
                      page={pagedRequests.data?.page ?? requestPage}
                      pageSize={
                        pagedRequests.data?.pageSize ?? REQUEST_PAGE_SIZE
                      }
                      requestFilter={requestFilter}
                      executionFilter={executionFilter}
                      canCreateRequest={Boolean(
                        runtime.data?.operatorCreateRequestsEnabled,
                      )}
                      onChangeTab={(tab) => {
                        setRequestTab(tab);
                        setRequestPage(1);
                      }}
                      onChangeRequestFilter={(value) => {
                        setRequestFilter(value);
                        setRequestPage(1);
                      }}
                      onChangeExecutionFilter={(value) => {
                        setExecutionFilter(value);
                        setRequestPage(1);
                      }}
                      onChangePage={setRequestPage}
                      onOpenDetails={openRequestDetails}
                      onOpenCreateRequest={openCreateRequest}
                      onHide={() => setIsWorkbenchOpen(false)}
                    />
                  ) : (
                    <div className="flex min-h-[12rem] flex-col items-center justify-center gap-3 border-t p-6 text-center">
                      <ClipboardList className="h-8 w-8 text-muted-foreground" />
                      <div className="text-sm font-medium">
                        Process instances hidden
                      </div>
                      <Button
                        size="sm"
                        variant="secondary"
                        onClick={() => setIsWorkbenchOpen(true)}
                      >
                        Show workbench
                      </Button>
                    </div>
                  )}
                </Card>
              </>
            ) : (
              <RuntimePageContent
                runtime={runtime.data}
                counts={counts}
                events={runtime.data?.recentEvents ?? []}
              />
            )}
          </div>
        </main>

        <ModalFrame
          title="Request Details"
          open={modal === "request-details"}
          wide
          onClose={closeRequestDetails}
        >
          {detailRequest ? (
            <RequestDetails
              request={detailRequest}
              isPending={operatorAction.isPending || receiveMessage.isPending}
              onRestart={() =>
                detailRequest.incident &&
                operatorAction.mutate({
                  requestId: detailRequest.requestId,
                  payload: {
                    action: "restart",
                    expectedRevision: detailRequest.revision,
                    executionId: detailRequest.incident.executionId,
                    blockId: detailRequest.incident.blockId,
                  },
                })
              }
              onCancel={() =>
                operatorAction.mutate({
                  requestId: detailRequest.requestId,
                  payload: {
                    action: "cancel",
                    expectedRevision: detailRequest.revision,
                  },
                })
              }
              onSendMessage={(executionId, topic) =>
                receiveMessage.mutate({
                  requestId: detailRequest.requestId,
                  executionId,
                  topic,
                })
              }
            />
          ) : (
            <Empty text="Loading Request Details…" />
          )}
        </ModalFrame>

        <ModalFrame
          title="Create Request"
          open={modal === "create-request"}
          wide
          onClose={() => setModal(null)}
        >
          <CreateRequestPanel
            body={createRequestBody}
            error={createRequestError}
            isPending={createRequest.isPending}
            schema={workflow?.entry?.schema}
            example={requestExample}
            onChangeBody={setCreateRequestBody}
            onUseExample={() => {
              setCreateRequestBody(requestExample);
              setCreateRequestError("");
            }}
            onSubmit={submitCreateRequest}
          />
        </ModalFrame>

        <ModalFrame
          title={selectedBlock?.title ?? "Block"}
          open={modal === "block"}
          wide
          onClose={() => setModal(null)}
        >
          {selectedBlock ? (
            <BlockDetails
              block={selectedBlock}
              tokens={tokens.filter(
                (token) => token.blockId === selectedBlock.id,
              )}
            />
          ) : null}
        </ModalFrame>
      </SidebarInset>
    </SidebarProvider>
  );
}

export function RuntimePage() {
  return <ConsolePage view="runtime" />;
}

function OperatorSidebar(props: {
  runtime?: RuntimeSummary;
  counts: RequestCounts;
  activeCommitHash: string;
  commitOptions: string[];
  canCreateRequest: boolean;
  activeView: OperatorView;
  onChangeWorkflowCommitHash: (commitHash: string) => void;
  onOpenCreateRequest: () => void;
}) {
  return (
    <Sidebar collapsible="offcanvas" variant="inset">
      <SidebarHeader>
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton size="lg" isActive>
              <Activity className="text-primary" />
              <div className="min-w-0">
                <div className="truncate font-semibold">OrqFlow</div>
                <div className="truncate text-xs text-sidebar-foreground/70">
                  {props.runtime?.workflowDefinition.name ??
                    "No active workflow"}
                </div>
              </div>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarHeader>

      <SidebarContent>
        <SidebarGroup>
          <SidebarGroupLabel>Workflow Version</SidebarGroupLabel>
          <SidebarGroupContent>
            <Select
              value={props.activeCommitHash}
              disabled={props.commitOptions.length === 0}
              onValueChange={props.onChangeWorkflowCommitHash}
            >
              <SelectTrigger
                aria-label="Filter by workflow commit"
                className="h-8 w-full font-mono"
              >
                <SelectValue placeholder="No commits" />
              </SelectTrigger>
              <SelectContent>
                {props.commitOptions.map((commitHash) => (
                  <SelectItem key={commitHash} value={commitHash}>
                    {shortCommitHash(commitHash)}
                  </SelectItem>
                ))}
                {props.commitOptions.length === 0 ? (
                  <SelectItem value="all" disabled>
                    No commits
                  </SelectItem>
                ) : null}
              </SelectContent>
            </Select>
          </SidebarGroupContent>
        </SidebarGroup>

        <SidebarGroup>
          <SidebarGroupLabel>Operations</SidebarGroupLabel>
          <SidebarMenu>
            <SidebarMenuItem>
              <SidebarMenuButton
                asChild
                isActive={props.activeView === "instances"}
              >
                <Link to="/">
                  <ClipboardList />
                  <span>Instances</span>
                </Link>
              </SidebarMenuButton>
              <SidebarMenuBadge>{props.counts.active}</SidebarMenuBadge>
            </SidebarMenuItem>
            <SidebarMenuItem>
              <SidebarMenuButton
                asChild
                isActive={props.activeView === "runtime"}
              >
                <Link to="/runtime">
                  <History />
                  <span>Runtime</span>
                </Link>
              </SidebarMenuButton>
            </SidebarMenuItem>
          </SidebarMenu>
        </SidebarGroup>
      </SidebarContent>

      <SidebarFooter>
        <Button
          size="sm"
          className="w-full"
          disabled={!props.canCreateRequest}
          onClick={props.onOpenCreateRequest}
        >
          <Plus />
          New Request
        </Button>
      </SidebarFooter>
    </Sidebar>
  );
}

function ConsoleHeader(props: {
  runtime?: RuntimeSummary;
  activeCommitHash: string;
  isRefreshing: boolean;
}) {
  return (
    <header className="flex h-(--header-height) shrink-0 items-center gap-2 border-b bg-background px-4">
      <SidebarTrigger className="-ml-1" />
      <Separator
        orientation="vertical"
        className="mx-2 data-[orientation=vertical]:h-4"
      />
      <div className="min-w-0">
        <h1 className="truncate text-base font-medium">Operator Console</h1>
      </div>
      <div className="ml-auto flex items-center gap-2">
        <Badge
          variant={
            props.runtime?.workflowStatus.healthy ? "secondary" : "outline"
          }
        >
          {props.runtime?.workflowStatus.healthy
            ? "Healthy"
            : "Needs attention"}
        </Badge>
        <Badge variant="outline" className="hidden font-mono md:inline-flex">
          {shortCommitHash(props.activeCommitHash)}
        </Badge>
        {props.isRefreshing ? (
          <Badge variant="secondary" className="gap-1">
            <RefreshCcw className="h-3 w-3 animate-spin" />
            Syncing
          </Badge>
        ) : null}
        <ThemeToggle />
      </div>
    </header>
  );
}

function RuntimePageContent(props: {
  runtime?: RuntimeSummary;
  counts: RequestCounts;
  events: RequestEvent[];
}) {
  const workflow = props.runtime?.workflowDefinition;
  const status = props.runtime?.workflowStatus;
  const validationIssues = status?.validationIssues ?? [];
  const latestEventTitle =
    props.events.length > 0 ? friendlyEventTitle(props.events[0].type) : "None";
  const latestEventTime =
    props.events.length > 0
      ? formatDateTime(props.events[0].occurredAt)
      : "n/a";
  const eventCounts = summarizeEvents(props.events);
  const activeBlocks =
    workflow?.blocks.filter((block) =>
      props.events.some((event) => event.message.includes(block.id)),
    ) ?? [];

  return (
    <div className="grid gap-3 xl:grid-cols-[minmax(0,0.85fr)_minmax(32rem,1.15fr)]">
      <div className="space-y-3">
        <Card>
          <CardHeader>
            <CardTitle>Runtime</CardTitle>
            <p className="text-sm text-muted-foreground">
              Current deployment, request pressure, and operator action items.
            </p>
          </CardHeader>
          <CardContent>
            <div className="grid gap-x-6 md:grid-cols-2">
              <SummaryMetric
                label="Health"
                value={
                  status?.healthy
                    ? "Healthy"
                    : status
                      ? "Needs attention"
                      : "Loading"
                }
              />
              <SummaryMetric
                label="Workflow"
                value={workflow?.name ?? "No active workflow"}
              />
              <SummaryMetric
                label="Active requests"
                value={String(props.counts.active)}
              />
              <SummaryMetric
                label="Incidents"
                value={String(props.counts.incidents)}
              />
              <SummaryMetric
                label="Completed"
                value={String(props.counts.history)}
              />
              <SummaryMetric
                label="Recent events"
                value={String(props.events.length)}
              />
            </div>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>Deployment</CardTitle>
            <p className="text-sm text-muted-foreground">
              What code and workflow contract the runtime is serving.
            </p>
          </CardHeader>
          <CardContent>
            <div className="grid gap-x-6 md:grid-cols-2">
              <SummaryMetric
                label="Commit"
                value={
                  status?.commitHash
                    ? shortCommitHash(status.commitHash)
                    : "not reported"
                }
              />
              <SummaryMetric
                label="Source"
                value={status?.sourceRef ?? "local deployment"}
              />
              <SummaryMetric
                label="Contract updated"
                value={
                  status?.contractUpdatedAt
                    ? formatDateTime(status.contractUpdatedAt)
                    : "not reported"
                }
              />
              <SummaryMetric
                label="Blocks"
                value={String(workflow?.blocks.length ?? 0)}
              />
            </div>
          </CardContent>
        </Card>

        <Card>
          <CardHeader>
            <CardTitle>Needs attention</CardTitle>
            <p className="text-sm text-muted-foreground">
              Runtime errors, validation issues, and blocked process work.
            </p>
          </CardHeader>
          <CardContent className="space-y-4">
            {status?.lastError ? (
              <div className="rounded-md border border-destructive/40 bg-destructive/10 p-3 text-sm">
                <div className="font-medium text-destructive">
                  Runtime error
                </div>
                <p className="mt-1 text-muted-foreground">{status.lastError}</p>
              </div>
            ) : null}
            {validationIssues.length > 0 ? (
              <div className="space-y-3">
                {validationIssues.slice(0, 3).map((issue) => (
                  <div
                    key={`${issue.path}:${issue.message}`}
                    className="border-t border-border pt-3 first:border-t-0 first:pt-0"
                  >
                    <div className="font-medium">{issue.message}</div>
                    <div className="mt-1 font-mono text-xs text-muted-foreground">
                      {issue.path}
                    </div>
                    <div className="mt-1 text-sm text-muted-foreground">
                      {issue.fix}
                    </div>
                  </div>
                ))}
              </div>
            ) : null}
            {!status?.lastError &&
            validationIssues.length === 0 &&
            props.counts.incidents === 0 ? (
              <Empty text="No runtime errors, validation issues, or incidents." />
            ) : null}
            {props.counts.incidents > 0 ? (
              <Button asChild variant="secondary" size="sm">
                <Link to="/">Review incidents</Link>
              </Button>
            ) : null}
          </CardContent>
        </Card>
      </div>

      <div className="space-y-3">
        <Card>
          <CardHeader>
            <div className="flex flex-wrap items-start justify-between gap-3">
              <div>
                <CardTitle>Recent activity</CardTitle>
                <p className="text-sm text-muted-foreground">
                  The latest process events emitted by the runtime.
                </p>
              </div>
              <Badge variant="outline">{props.events.length} events</Badge>
            </div>
          </CardHeader>
          <CardContent>
            <div className="grid gap-x-6 md:grid-cols-3">
              <SummaryMetric label="Latest event" value={latestEventTitle} />
              <SummaryMetric label="Last seen" value={latestEventTime} />
              <SummaryMetric
                label="Active blocks"
                value={
                  activeBlocks.length > 0
                    ? activeBlocks
                        .slice(0, 2)
                        .map((block) => block.title)
                        .join(", ")
                    : "No recent block activity"
                }
              />
            </div>
          </CardContent>
        </Card>

        {eventCounts.length > 0 ? (
          <Card>
            <CardHeader>
              <CardTitle>Event mix</CardTitle>
              <p className="text-sm text-muted-foreground">
                A quick read on what the runtime has been doing.
              </p>
            </CardHeader>
            <CardContent>
              <div className="flex flex-wrap gap-2">
                {eventCounts.map((item) => (
                  <Badge key={item.label} variant="secondary">
                    {item.label}: {item.count}
                  </Badge>
                ))}
              </div>
            </CardContent>
          </Card>
        ) : null}

        <Card>
          <CardHeader>
            <CardTitle>Event feed</CardTitle>
            <p className="text-sm text-muted-foreground">
              Use this to trace why requests moved, waited, failed, or finished.
            </p>
          </CardHeader>
          <CardContent>
            <RuntimeStream events={props.events} />
          </CardContent>
        </Card>
      </div>
    </div>
  );
}

function summarizeEvents(events: RequestEvent[]) {
  const counts = new Map<string, number>();
  for (const event of events) {
    const label = friendlyEventTitle(event.type);
    counts.set(label, (counts.get(label) ?? 0) + 1);
  }
  return Array.from(counts, ([label, count]) => ({ label, count }))
    .sort((left, right) => right.count - left.count)
    .slice(0, 6);
}

function RequestWorkbench(props: {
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
  canCreateRequest: boolean;
  onChangeTab: (tab: RequestTab) => void;
  onChangeRequestFilter: (value: string) => void;
  onChangeExecutionFilter: (value: string) => void;
  onChangePage: (page: number) => void;
  onOpenDetails: (requestId: string) => void;
  onOpenCreateRequest: () => void;
  onHide: () => void;
}) {
  const tabs: { id: RequestTab; label: string }[] = [
    { id: "active", label: "Active" },
    { id: "incidents", label: "Incidents" },
    { id: "history", label: "History" },
  ];

  return (
    <Card
      className={cn(
        "gap-0 overflow-hidden rounded-md border-border bg-card/95 py-0 text-card-foreground shadow-sm",
        props.embedded &&
          "rounded-none border-x-0 border-b-0 bg-transparent shadow-none",
        props.className,
      )}
    >
      <div className="flex h-full flex-col">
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
            {props.canCreateRequest ? (
              <Button
                size="sm"
                variant="default"
                onClick={props.onOpenCreateRequest}
              >
                <Plus className="mr-2 h-4 w-4" />
                New Request
              </Button>
            ) : null}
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
              placeholder="e.g. request id, customer, status…"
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
              placeholder="e.g. execution id or current step…"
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
              <TableHead className="text-right">Rev</TableHead>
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
                  <span className="block max-w-[18rem] truncate">
                    {request.requestId}
                  </span>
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
                  {request.workflowCommitHash}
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
                  <span className="block max-w-[12rem] truncate">
                    {businessKey(request)}
                  </span>
                </TableCell>
                <TableCell className="text-right font-mono text-xs text-muted-foreground tabular-nums">
                  {request.revision}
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

function ModalFrame(props: {
  title: string;
  open: boolean;
  wide?: boolean;
  children: ReactNode;
  onClose: () => void;
}) {
  if (!props.open) {
    return null;
  }
  return (
    <Dialog open={props.open} onOpenChange={(open) => !open && props.onClose()}>
      <DialogContent
        aria-label={props.title}
        className={cn(
          "max-h-[85vh] gap-0 overflow-hidden p-0 sm:max-w-[min(calc(100vw-2rem),42rem)]",
          props.wide && "sm:max-w-[min(calc(100vw-2rem),56rem)]",
        )}
      >
        <DialogHeader className="border-b px-6 py-4">
          <DialogTitle>{props.title}</DialogTitle>
          <DialogDescription className="sr-only">
            {props.title} dialog
          </DialogDescription>
        </DialogHeader>
        <div className="max-h-[calc(85vh-4rem)] min-w-0 space-y-4 overflow-y-auto p-5 sm:p-6">
          {props.children}
        </div>
      </DialogContent>
    </Dialog>
  );
}

function CreateRequestPanel(props: {
  body: string;
  error: string;
  isPending: boolean;
  schema?: Record<string, unknown>;
  example: string;
  onChangeBody: (body: string) => void;
  onUseExample: () => void;
  onSubmit: () => void;
}) {
  return (
    <Stack>
      <div className="grid min-w-0 items-start gap-4 xl:grid-cols-[minmax(0,1fr)_minmax(16rem,0.65fr)]">
        <div className="flex min-w-0 flex-col gap-3">
          <label className="flex min-w-0 flex-col gap-1.5 text-xs font-medium text-muted-foreground">
            Payload
            <Textarea
              className="min-h-[22rem] w-full min-w-0 resize-y overflow-auto font-mono text-xs leading-5 break-all whitespace-pre-wrap"
              wrap="soft"
              spellCheck={false}
              value={props.body}
              onChange={(event) => props.onChangeBody(event.target.value)}
            />
          </label>
          {props.error ? (
            <Alert variant="destructive">
              <AlertTitle>Invalid payload</AlertTitle>
              <AlertDescription>{props.error}</AlertDescription>
            </Alert>
          ) : null}
          <div className="flex flex-wrap justify-end gap-2 overflow-hidden">
            <Button
              type="button"
              variant="secondary"
              disabled={props.isPending}
              onClick={props.onUseExample}
            >
              <FileJson className="mr-2 h-4 w-4" />
              Example
            </Button>
            <Button
              type="button"
              disabled={props.isPending}
              onClick={props.onSubmit}
            >
              <Plus className="mr-2 h-4 w-4" />
              Create
            </Button>
          </div>
        </div>
        <TechnicalDetails title="Expected JSON">
          <pre className="max-h-72 overflow-auto rounded-lg bg-background p-3 text-xs text-muted-foreground">
            {formatJSON(props.schema ?? {})}
          </pre>
          <pre className="max-h-72 overflow-auto rounded-lg bg-background p-3 text-xs text-muted-foreground">
            {props.example}
          </pre>
        </TechnicalDetails>
      </div>
    </Stack>
  );
}

function RequestDetails(props: {
  request: Request;
  isPending: boolean;
  onRestart: () => void;
  onCancel: () => void;
  onSendMessage: (executionId: string, topic: string) => void;
}) {
  const request = props.request;
  const canCancel = !isTerminalRequest(request);
  const events = request.events ?? [];
  const step = currentStep(request);
  const key = businessKey(request);
  const waitingExecution = request.activeExecutions.find(
    (execution) => execution.status === "waiting" && execution.waitingTopic,
  );
  const waitingTopic = waitingExecution?.waitingTopic ?? "";
  return (
    <Stack>
      <section
        className={cn(
          "space-y-4",
          request.incident ? "border-t border-amber-500/40 pt-4" : "",
        )}
      >
        <div className="flex flex-wrap items-center justify-between gap-3">
          <RequestStateBadge request={request} />
          <span className="font-mono text-xs text-muted-foreground tabular-nums">
            Updated {formatDateTime(request.updatedAt)}
          </span>
        </div>
        <div>
          <h3 className="text-xl font-semibold tracking-tight text-pretty">
            Request <span translate="no">{shortId(request.requestId)}</span>
          </h3>
          <p className="mt-1 max-w-2xl text-sm leading-6 text-muted-foreground">
            {describeRequestState(request, step, key)}
          </p>
        </div>
        <div className="grid gap-x-6 md:grid-cols-3">
          <SummaryMetric label="Current Step" value={step} />
          <SummaryMetric label="Customer" value={key} />
          <SummaryMetric
            label="Started"
            value={formatDateTime(request.createdAt)}
          />
        </div>
      </section>

      {request.incident ? (
        <InfoCard
          title="Needs Attention"
          meta={request.incident.blockId}
          tone="warning"
        >
          <div className="flex flex-col gap-4 md:flex-row md:items-start md:justify-between">
            <div className="min-w-0 space-y-1">
              <p className="font-medium text-foreground">
                Incident paused this request.
              </p>
              <p className="leading-6 text-muted-foreground">
                {request.incident.reason}
              </p>
            </div>
            <div className="flex shrink-0 flex-wrap gap-2">
              <Button
                variant="secondary"
                disabled={props.isPending}
                onClick={props.onRestart}
              >
                <RefreshCcw className="mr-2 h-4 w-4" />
                Restart
              </Button>
              <Button
                variant="destructive"
                disabled={!canCancel || props.isPending}
                onClick={() => {
                  if (
                    window.confirm(
                      "Cancel this request? This stops unfinished work.",
                    )
                  ) {
                    props.onCancel();
                  }
                }}
              >
                <XCircle className="mr-2 h-4 w-4" />
                Cancel
              </Button>
            </div>
          </div>
        </InfoCard>
      ) : canCancel ? (
        <InfoCard title="Actions">
          <div className="flex flex-col gap-3 md:flex-row md:items-center md:justify-between">
            <p className="text-muted-foreground">
              Stop this request if it should no longer continue through the
              workflow.
            </p>
            <Button
              variant="destructive"
              disabled={props.isPending}
              onClick={() => {
                if (
                  window.confirm(
                    "Cancel this request? This stops unfinished work.",
                  )
                ) {
                  props.onCancel();
                }
              }}
            >
              <XCircle className="mr-2 h-4 w-4" />
              Cancel Request
            </Button>
          </div>
        </InfoCard>
      ) : null}

      {waitingExecution && waitingTopic ? (
        <InfoCard title="Waiting for Message" meta={waitingTopic}>
          <div className="flex flex-col gap-4 md:flex-row md:items-center md:justify-between">
            <div className="min-w-0 space-y-1">
              <p className="font-medium text-foreground">
                This receive task is paused until a message arrives.
              </p>
              <p className="text-muted-foreground">
                Send a test message to continue the request to the next block.
              </p>
            </div>
            <Button
              variant="default"
              disabled={props.isPending}
              onClick={() =>
                props.onSendMessage(waitingExecution.executionId, waitingTopic)
              }
            >
              <MessageSquareText className="mr-2 h-4 w-4" />
              Send Message
            </Button>
          </div>
        </InfoCard>
      ) : null}

      <InfoCard
        title="Recent Activity"
        meta={events.length > 5 ? `${events.length} total events` : undefined}
      >
        <CompactTimeline events={recentEvents(events, 5)} />
      </InfoCard>

      <TechnicalDetails title="Technical Details">
        <div className="grid gap-3 md:grid-cols-2">
          <KV label="Request ID" value={request.requestId} />
          <KV label="Workflow Commit" value={request.workflowCommitHash} />
          <KV label="Status" value={request.status} />
          <KV label="Revision" value={String(request.revision)} />
        </div>
        {request.activeExecutions.length > 0 ? (
          <InfoCard title="Executions">
            <Stack>
              {request.activeExecutions.map((execution) => (
                <KV
                  key={execution.executionId}
                  label={execution.blockId}
                  value={`${execution.status} - ${execution.executionId}`}
                />
              ))}
            </Stack>
          </InfoCard>
        ) : null}
        <InfoCard title="Context">
          <pre className="max-h-64 overflow-auto rounded-lg bg-background p-3 text-xs text-muted-foreground">
            {JSON.stringify(request.context, null, 2)}
          </pre>
        </InfoCard>
      </TechnicalDetails>
    </Stack>
  );
}

function BlockDetails(props: { block: WorkflowBlock; tokens: FlowToken[] }) {
  const incidentCount = props.tokens.filter(
    (token) => token.tone === "incident",
  ).length;
  const activeCount = props.tokens.length - incidentCount;
  const outgoing = props.block.outgoing ?? [];
  const channelLabel = props.block.kind === "receive" ? "Message" : "Topic";
  const nextWakeUpAt = props.tokens.find((token) => token.wakeUpAt)?.wakeUpAt;
  return (
    <Stack>
      <section className="space-y-3">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-0">
            <div className="text-sm text-muted-foreground">
              {blockKindLabel(props.block.kind)}
            </div>
            <h3 className="mt-1 text-xl font-semibold tracking-tight text-pretty">
              {props.block.title}
            </h3>
            {props.block.description ? (
              <p className="mt-2 max-w-xl text-sm leading-6 text-muted-foreground">
                {props.block.description}
              </p>
            ) : null}
          </div>
          <div className="flex flex-wrap justify-end gap-2">
            {activeCount > 0 ? (
              <Badge variant="default">{activeCount} active</Badge>
            ) : null}
            {incidentCount > 0 ? (
              <Badge variant="destructive">{incidentCount} incident</Badge>
            ) : null}
            {activeCount === 0 && incidentCount === 0 ? (
              <Badge variant="secondary">No live requests</Badge>
            ) : null}
          </div>
        </div>
      </section>

      <InfoCard title="Block Summary" meta={props.block.id}>
        <div className="grid gap-x-6 md:grid-cols-2">
          <SummaryMetric
            label="Type"
            value={blockKindLabel(props.block.kind)}
          />
          <SummaryMetric label="Color" value={props.block.color ?? "white"} />
          {props.block.topic ? (
            <SummaryMetric label={channelLabel} value={props.block.topic} />
          ) : null}
          {props.block.duration ? (
            <SummaryMetric label="Timer" value={props.block.duration} />
          ) : null}
          {nextWakeUpAt ? (
            <SummaryMetric
              label="Wake Up"
              value={formatDateTime(nextWakeUpAt)}
            />
          ) : null}
          {props.block.retry ? (
            <SummaryMetric
              label="Retry"
              value={`${props.block.retry.maxAttempts} attempts${
                props.block.retry.backoff
                  ? `, ${props.block.retry.backoff} backoff`
                  : ""
              }`}
            />
          ) : null}
          <SummaryMetric
            label="Routes"
            value={outgoing.length > 0 ? String(outgoing.length) : "terminal"}
          />
        </div>
      </InfoCard>

      {outgoing.length > 0 ? (
        <InfoCard title="Outgoing Routes">
          <RouteList routes={outgoing} />
        </InfoCard>
      ) : null}

      {props.tokens.length > 0 ? (
        <InfoCard title="Requests Here" meta={`${props.tokens.length} tokens`}>
          <TokenList tokens={props.tokens} />
        </InfoCard>
      ) : null}

      <TechnicalDetails title="Technical Details">
        <div className="grid gap-3 md:grid-cols-2">
          <KV label="ID" value={props.block.id} />
          <KV label="Kind" value={props.block.kind} />
          {props.block.layout ? (
            <KV
              label="Layout"
              value={`${props.block.layout.x}, ${props.block.layout.y}`}
            />
          ) : null}
          <KV
            label="Outgoing"
            value={outgoing.map((edge) => edge.to).join(", ") || "terminal"}
          />
          {props.block.topic ? (
            <KV label={channelLabel} value={props.block.topic} />
          ) : null}
          {props.block.kind === "timer" ? (
            <KV label="Duration" value={props.block.duration ?? "n/a"} />
          ) : null}
        </div>
      </TechnicalDetails>
    </Stack>
  );
}

function RouteList(props: { routes: NonNullable<WorkflowBlock["outgoing"]> }) {
  return (
    <div className="grid gap-2">
      {props.routes.map((route) => (
        <div
          key={route.id || route.to}
          className="space-y-2 rounded-lg bg-muted/25 p-3"
        >
          <div className="flex flex-wrap items-center justify-between gap-2">
            <span className="font-medium" translate="no">
              {route.to}
            </span>
            {route.default ? <Badge variant="secondary">Default</Badge> : null}
            {route.loopRole ? (
              <Badge variant="secondary">
                {route.loopRole === "repeat" ? "Repeat" : "Exit"}
              </Badge>
            ) : null}
          </div>
          {route.condition ? (
            <div className="rounded-lg bg-muted/70 px-2.5 py-1.5 font-mono text-xs text-muted-foreground">
              {route.condition}
            </div>
          ) : null}
          {route.annotation ? (
            <p className="text-sm leading-6 text-muted-foreground">
              {route.annotation}
            </p>
          ) : null}
        </div>
      ))}
    </div>
  );
}

function blockKindLabel(kind: string) {
  switch (kind) {
    case "service":
      return "Cube";
    case "receive":
      return "Receiver";
    case "timer":
      return "Timer";
    case "task":
      return "Task";
    case "start":
      return "Start";
    case "finish":
      return "Finish";
    case "kill":
      return "Kill";
    case "exclusive_gateway":
      return "Exclusive Gateway";
    case "loop_gateway":
      return "Loop Gateway";
    case "parallel_gateway":
      return "Parallel Gateway";
    case "inclusive_gateway":
      return "Inclusive Gateway";
    case "subprocess":
      return "Subprocess";
    case "default":
      return "Default";
    default:
      return kind;
  }
}

function RuntimeStream(props: { events: RequestEvent[] }) {
  if (props.events.length === 0) {
    return <Empty text="No runtime events." />;
  }
  return (
    <Stack>
      <InfoCard
        title="Latest Runtime Events"
        meta={`${props.events.length} shown`}
      >
        <CompactTimeline events={recentEvents(props.events, 12)} />
      </InfoCard>
    </Stack>
  );
}

function CompactTimeline(props: { events: RequestEvent[] }) {
  if (props.events.length === 0) {
    return <Empty text="No activity yet." />;
  }
  return (
    <ol className="space-y-3">
      {props.events.map((event) => (
        <li key={event.eventId} className="flex gap-3">
          <span className="mt-1.5 h-2.5 w-2.5 shrink-0 rounded-full bg-primary shadow-[0_0_0_4px_hsl(var(--primary)/0.12)]" />
          <div className="min-w-0 flex-1 rounded-xl border border-border bg-background/65 px-3 py-2">
            <div className="flex flex-wrap items-center justify-between gap-2">
              <p className="font-medium text-foreground">
                {friendlyEventTitle(event.type)}
              </p>
              <time className="font-mono text-xs text-muted-foreground tabular-nums">
                {formatDateTime(event.occurredAt)}
              </time>
            </div>
            <p className="mt-1 text-sm leading-6 text-muted-foreground">
              {event.message}
            </p>
          </div>
        </li>
      ))}
    </ol>
  );
}

function InfoCard(props: {
  title: string;
  meta?: string;
  tone?: "default" | "warning";
  children: ReactNode;
}) {
  const tone = props.tone === "warning" ? "bg-amber-500/10" : "";
  return (
    <section className={`space-y-3 rounded-lg text-sm ${tone}`}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h3 className="text-sm font-semibold text-foreground">{props.title}</h3>
        {props.meta ? (
          <span
            className="font-mono text-xs text-muted-foreground tabular-nums"
            translate="no"
          >
            {props.meta}
          </span>
        ) : null}
      </div>
      {props.children}
    </section>
  );
}

function SummaryMetric(props: { label: string; value: string }) {
  return (
    <div className="min-w-0 rounded-md bg-muted/25 p-3">
      <div className="text-sm text-muted-foreground">{props.label}</div>
      <div
        className="mt-1 truncate text-sm font-medium text-foreground"
        translate="no"
      >
        {props.value}
      </div>
    </div>
  );
}

function TechnicalDetails(props: { title: string; children: ReactNode }) {
  return (
    <details className="group self-start rounded-lg bg-muted/20 p-3">
      <summary className="cursor-pointer list-none text-sm font-medium text-muted-foreground transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background focus-visible:outline-none">
        <span>{props.title}</span>
        <span className="ml-2 text-xs text-muted-foreground group-open:hidden">
          Show
        </span>
        <span className="ml-2 hidden text-xs text-muted-foreground group-open:inline">
          Hide
        </span>
      </summary>
      <div className="mt-3 space-y-3">{props.children}</div>
    </details>
  );
}

function TokenList(props: { tokens: FlowToken[] }) {
  return (
    <div className="grid gap-2">
      {props.tokens.map((token) => (
        <div
          key={token.requestId}
          className="flex items-center justify-between gap-3 rounded-lg bg-muted/25 p-3"
        >
          <div className="min-w-0">
            <div className="font-medium" translate="no">
              Request {shortId(token.requestId)}
            </div>
            <div className="mt-0.5 font-mono text-xs text-muted-foreground tabular-nums">
              {formatDateTime(token.updatedAt)}
            </div>
            {token.wakeUpAt ? (
              <div className="mt-0.5 font-mono text-xs text-muted-foreground tabular-nums">
                wake {formatDateTime(token.wakeUpAt)}
              </div>
            ) : null}
            {typeof token.attempts === "number" && token.attempts > 0 ? (
              <div className="mt-0.5 font-mono text-xs text-muted-foreground tabular-nums">
                attempt {token.attempts}
              </div>
            ) : null}
          </div>
          <Badge
            variant={token.tone === "incident" ? "destructive" : "default"}
          >
            {token.tone === "incident" ? "Incident" : "Active"}
          </Badge>
        </div>
      ))}
    </div>
  );
}

function KV(props: { label: string; value: string }) {
  return (
    <div className="min-w-0 rounded-md bg-muted/25 p-3 text-xs">
      <div className="text-muted-foreground">{props.label}</div>
      <div className="mt-1 text-sm break-all text-foreground" translate="no">
        {props.value}
      </div>
    </div>
  );
}

function Stack(props: { children: ReactNode }) {
  return <div className="space-y-3">{props.children}</div>;
}

function Empty(props: { text: string }) {
  return (
    <div className="rounded-lg border border-dashed border-border p-4 text-sm text-muted-foreground">
      {props.text}
    </div>
  );
}

function formatJSON(value: unknown) {
  return JSON.stringify(value, null, 2);
}

export function buildFlowTokens(requests: Request[]) {
  return requests.flatMap((request): FlowToken[] => {
    if (isTerminalRequest(request)) {
      return [];
    }
    const tokens: FlowToken[] = [];
    if (request.incident) {
      tokens.push({
        requestId: request.requestId,
        blockId: request.incident.blockId,
        status: request.status,
        tone: "incident",
        updatedAt: request.updatedAt,
      });
    }

    for (const activeExecution of request.activeExecutions.filter((execution) =>
      isLiveExecutionStatus(execution.status),
    )) {
      tokens.push({
        requestId: request.requestId,
        blockId: activeExecution.blockId,
        status: activeExecution.status,
        tone: "active",
        updatedAt: activeExecution.updatedAt,
        wakeUpAt: activeExecution.wakeUpAt,
        attempts: activeExecution.attempts,
      });
    }

    if (tokens.length > 0) {
      return tokens;
    }

    const activeBlock = Object.values(request.blocks).find((block) =>
      ["active", "running", "waiting"].includes(block.status),
    );
    if (!activeBlock) {
      return [];
    }
    return [
      {
        requestId: request.requestId,
        blockId: activeBlock.blockId,
        status: activeBlock.status,
        tone: "active",
        updatedAt: request.updatedAt,
      },
    ];
  });
}

function buildRequestCounts(requests: Request[]): RequestCounts {
  return {
    active: requests.filter((request) => !isTerminalRequest(request)).length,
    incidents: requests.filter(isIncidentRequest).length,
    history: requests.filter(isTerminalRequest).length,
  };
}

function filterRequestsByWorkflowCommitHash(
  requests: Request[],
  commitHash: string,
) {
  if (commitHash === "all") {
    return requests;
  }
  return requests.filter(
    (request) => request.workflowCommitHash === commitHash,
  );
}

export function buildWorkflowCommitOptions(
  requests: Request[],
  runtime?: RuntimeSummary,
) {
  const commits = new Set<string>();
  for (const request of requests) {
    if (request.workflowCommitHash) {
      commits.add(request.workflowCommitHash);
    }
  }
  if (runtime?.workflowStatus.commitHash) {
    commits.add(runtime.workflowStatus.commitHash);
  }
  return [...commits].sort((left, right) =>
    right.localeCompare(left, undefined, { numeric: true }),
  );
}

function shortCommitHash(commitHash: string) {
  if (commitHash.startsWith("local:")) {
    return commitHash.slice(0, "local:".length + 8);
  }
  if (commitHash.startsWith("graph:")) {
    return commitHash.slice(0, "graph:".length + 8);
  }
  return commitHash.slice(0, 8);
}

function isLiveExecutionStatus(status: string) {
  return ["active", "running", "waiting"].includes(status);
}

function RequestStateBadge(props: { request: Request }) {
  const incident = isIncidentRequest(props.request);
  const terminal = isTerminalRequest(props.request);
  const dot = incident
    ? "bg-destructive"
    : terminal
      ? "bg-emerald-500"
      : "bg-primary";
  const label = incident ? "Incident" : terminal ? "Finished" : "Active";
  const tone = incident
    ? "border-destructive/30 bg-destructive/10 text-destructive"
    : terminal
      ? "border-emerald-500/30 bg-emerald-500/10 text-emerald-700 dark:text-emerald-300"
      : "border-primary/30 bg-primary/10 text-primary";
  return (
    <div
      className={cn(
        "inline-flex items-center gap-2 rounded-full border px-2.5 py-1.5 text-xs font-medium",
        tone,
      )}
    >
      <span className={cn("h-2.5 w-2.5 rounded-full", dot)} />
      {label}
    </div>
  );
}

function recentEvents(events: RequestEvent[], limit: number) {
  return [...events]
    .sort((left, right) => right.occurredAt.localeCompare(left.occurredAt))
    .slice(0, limit);
}

function shortId(value: string) {
  return value.length > 8 ? value.slice(0, 8) : value;
}

function describeRequestState(request: Request, step: string, key: string) {
  if (request.incident) {
    return `Customer ${key} is paused at ${step}. Fix the incident, then restart the request.`;
  }
  if (isTerminalRequest(request)) {
    return `Customer ${key} has finished the workflow. The request is now in history.`;
  }
  return `Customer ${key} is moving through the workflow at ${step}.`;
}

function friendlyEventTitle(type: string) {
  return type
    .replace(/[_-]+/g, " ")
    .replace(/\b\w/g, (letter) => letter.toUpperCase());
}

function currentStep(request: Request) {
  if (request.incident) {
    return request.incident.blockId;
  }
  if (isTerminalRequest(request)) {
    return "finished";
  }
  if (request.activeExecutions.length > 0) {
    return request.activeExecutions
      .map((execution) => execution.blockId)
      .join(", ");
  }
  const activeBlock = Object.values(request.blocks).find((block) =>
    ["active", "running", "waiting"].includes(block.status),
  );
  if (activeBlock) {
    return activeBlock.blockId;
  }
  return "pending";
}

function businessKey(request: Request) {
  const value =
    request.context.customer_id ??
    request.context.business_key ??
    request.context.order_id ??
    request.context.id;
  return typeof value === "string" || typeof value === "number"
    ? String(value)
    : "n/a";
}

function isIncidentRequest(request: Request) {
  return Boolean(request.incident) || request.status.startsWith("incident");
}

function isTerminalRequest(request: Request) {
  return ["completed", "cancelled", "failed"].includes(request.status);
}

function formatDateTime(value: string) {
  if (!value) {
    return "n/a";
  }
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return value;
  }
  return date.toLocaleString(undefined, {
    month: "2-digit",
    day: "2-digit",
    hour: "2-digit",
    minute: "2-digit",
    second: "2-digit",
  });
}
