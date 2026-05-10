import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import type { ReactNode } from "react";
import { useDeferredValue, useEffect, useMemo, useState } from "react";

import { getJSON, postJSON } from "@/api/client";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { cn } from "@/lib/utils";
import { FlowCanvas, type FlowToken } from "./flow-canvas";
import type {
  Modal,
  Request,
  RequestEvent,
  RuntimeSummary,
  WorkflowBlock,
} from "./types";

type RequestTab = "active" | "incidents" | "history";

type RequestCounts = Record<RequestTab, number>;

type RequestsPage = {
  items: Request[];
  total: number;
  page: number;
  pageSize: number;
};

const REQUEST_PAGE_SIZE = 30;
const RUNTIME_REFETCH_INTERVAL_MS = 2000;

export function ConsolePage() {
  const queryClient = useQueryClient();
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
  const [isVersionSelectorOpen, setIsVersionSelectorOpen] = useState(true);
  const requestFilterDeferred = useDeferredValue(requestFilter);
  const executionFilterDeferred = useDeferredValue(executionFilter);

  const runtime = useQuery({
    queryKey: ["runtime"],
    queryFn: () => getJSON<RuntimeSummary>("/api/v1/operator/runtime"),
    refetchInterval: RUNTIME_REFETCH_INTERVAL_MS,
  });
  const requests = useQuery({
    queryKey: ["requests"],
    queryFn: () => getJSON<Request[]>("/api/v1/operator/requests"),
    refetchInterval: RUNTIME_REFETCH_INTERVAL_MS,
  });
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
  const pagedRequests = useQuery({
    queryKey: [
      "requests-page",
      requestTab,
      requestFilterDeferred,
      executionFilterDeferred,
      effectiveWorkflowCommitHashFilter,
      requestPage,
    ],
    queryFn: () => {
      const params = new URLSearchParams({
        tab: requestTab,
        workflowCommitHash: effectiveWorkflowCommitHashFilter,
        requestSearch: requestFilterDeferred,
        executionSearch: executionFilterDeferred,
        page: String(requestPage),
        pageSize: String(REQUEST_PAGE_SIZE),
      });
      return getJSON<RequestsPage>(
        `/api/v1/operator/requests/search?${params}`,
      );
    },
    refetchInterval: RUNTIME_REFETCH_INTERVAL_MS,
  });
  const requestDetails = useQuery({
    queryKey: ["request", detailRequestId],
    queryFn: () => getJSON<Request>(`/api/v1/requests/${detailRequestId}`),
    enabled: Boolean(detailRequestId),
    refetchInterval: RUNTIME_REFETCH_INTERVAL_MS,
  });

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
  const validationIssues = runtime.data?.workflowStatus.validationIssues ?? [];
  const selectedBlock = workflow?.blocks?.find(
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

  const operatorAction = useMutation({
    mutationFn: ({
      requestId,
      payload,
    }: {
      requestId: string;
      payload: unknown;
    }) => postJSON(`/api/v1/operator/requests/${requestId}/actions`, payload),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["requests"] });
      void queryClient.invalidateQueries({
        queryKey: ["request", detailRequestId],
      });
      void queryClient.invalidateQueries({ queryKey: ["runtime"] });
    },
  });

  const receiveMessage = useMutation({
    mutationFn: ({
      requestId,
      executionId,
      topic,
    }: {
      requestId: string;
      executionId: string;
      topic: string;
    }) =>
      postJSON(
        `/api/v1/requests/${requestId}/executions/${executionId}/messages/${topic}`,
        {
          payload: {
            approved_by: "operator",
            comment: "Approved from OrqFlow Operator",
            received_at: new Date().toISOString(),
          },
        },
      ),
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["requests"] });
      void queryClient.invalidateQueries({ queryKey: ["requests-page"] });
      void queryClient.invalidateQueries({
        queryKey: ["request", detailRequestId],
      });
      void queryClient.invalidateQueries({ queryKey: ["runtime"] });
    },
  });

  const createRequest = useMutation({
    mutationFn: (payload: unknown) =>
      postJSON<Request>("/api/v1/operator/requests", payload),
    onSuccess: (request) => {
      void queryClient.invalidateQueries({ queryKey: ["requests"] });
      void queryClient.invalidateQueries({ queryKey: ["requests-page"] });
      void queryClient.invalidateQueries({ queryKey: ["runtime"] });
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

  return (
    <main className="flex h-screen flex-col overflow-hidden bg-background text-foreground">
      <div className="relative min-h-0 flex-1 px-3 pt-3">
        <FlowCanvas
          blocks={workflow?.blocks ?? []}
          tokens={tokens}
          now={runtime.data?.system.now}
          onSelectBlock={(blockId) => {
            setSelectedBlockId(blockId);
            setModal("block");
          }}
        />

        <FloatingToolbar
          open={isVersionSelectorOpen}
          workflowCommitHashFilter={effectiveWorkflowCommitHashFilter}
          workflowCommitHashOptions={commitOptions}
          onToggleOpen={() => setIsVersionSelectorOpen((current) => !current)}
          onChangeWorkflowCommitHash={(value) => {
            setWorkflowCommitHashFilter(value);
            setRequestPage(1);
          }}
        />

        {!isWorkbenchOpen ? (
          <WorkbenchToggle
            total={pagedRequests.data?.total ?? 0}
            onOpen={() => setIsWorkbenchOpen(true)}
          />
        ) : null}
      </div>

      {isWorkbenchOpen ? (
        <RequestWorkbench
          activeTab={requestTab}
          counts={counts}
          requests={visibleRequests}
          isLoading={pagedRequests.isLoading}
          total={pagedRequests.data?.total ?? 0}
          page={pagedRequests.data?.page ?? requestPage}
          pageSize={pagedRequests.data?.pageSize ?? REQUEST_PAGE_SIZE}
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
          onOpenCreateRequest={() => {
            setCreateRequestBody(requestExample);
            setCreateRequestError("");
            setModal("create-request");
          }}
          onHide={() => setIsWorkbenchOpen(false)}
        />
      ) : null}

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
        title="Validation Issues"
        open={modal === "issues"}
        onClose={() => setModal(null)}
      >
        {validationIssues.length === 0 ? (
          <Empty text="No validation issues." />
        ) : (
          <Stack>
            {validationIssues.map((issue) => (
              <InfoCard
                key={`${issue.path}:${issue.message}`}
                title={issue.type}
                meta={issue.path}
                tone="warning"
              >
                <p>{issue.message}</p>
                <p className="text-amber-700 dark:text-amber-200/80">
                  Fix: {issue.fix}
                </p>
              </InfoCard>
            ))}
          </Stack>
        )}
      </ModalFrame>

      <ModalFrame
        title="Runtime Stream"
        open={modal === "runtime"}
        wide
        onClose={() => setModal(null)}
      >
        <RuntimeStream events={runtime.data?.recentEvents ?? []} />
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
    </main>
  );
}

function FloatingToolbar(props: {
  open: boolean;
  workflowCommitHashFilter: string;
  workflowCommitHashOptions: string[];
  onToggleOpen: () => void;
  onChangeWorkflowCommitHash: (commitHash: string) => void;
}) {
  if (!props.open) {
    return (
      <button
        type="button"
        className="absolute left-5 top-5 z-10 rounded-lg border border-border bg-card/95 px-4 py-3 text-sm font-medium text-card-foreground shadow-lg backdrop-blur transition-colors hover:bg-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
        onClick={props.onToggleOpen}
      >
        Workflow Commit
      </button>
    );
  }
  return (
    <div className="absolute left-5 top-5 z-10 w-[min(22rem,calc(100vw-2.5rem))] rounded-lg border border-border bg-card/95 p-3 text-card-foreground shadow-lg backdrop-blur">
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
        className="mt-1.5 flex h-10 w-full rounded-md border border-input bg-background px-3 py-2 font-mono text-sm text-foreground ring-offset-background focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2"
        value={props.workflowCommitHashFilter}
        disabled={props.workflowCommitHashOptions.length === 0}
        onChange={(event) =>
          props.onChangeWorkflowCommitHash(event.target.value)
        }
      >
        {props.workflowCommitHashOptions.map((commitHash) => (
          <option key={commitHash} value={commitHash}>
            {shortCommitHash(commitHash)}
          </option>
        ))}
        {props.workflowCommitHashOptions.length === 0 ? (
          <option value="all">No commits</option>
        ) : null}
      </select>
    </div>
  );
}

function WorkbenchToggle(props: { total: number; onOpen: () => void }) {
  return (
    <button
      type="button"
      className="absolute bottom-5 left-5 z-10 flex items-center gap-3 rounded-lg border border-border bg-card/95 px-4 py-3 text-sm font-medium text-card-foreground shadow-lg backdrop-blur transition-colors hover:bg-muted focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring"
      onClick={props.onOpen}
    >
      <span>Process Instances</span>
      <span className="rounded-full border border-border bg-background px-2 py-0.5 font-mono text-xs tabular-nums text-muted-foreground">
        {props.total}
      </span>
    </button>
  );
}

function RequestWorkbench(props: {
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
    <Card className="mx-3 mb-3 h-[43vh] min-h-[22rem] overflow-hidden rounded-lg border-border bg-card/95 text-card-foreground shadow-lg shadow-background/10 backdrop-blur">
      <div className="flex h-full flex-col">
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
                    "rounded-lg px-3 py-2 text-sm font-medium transition-colors hover:bg-background hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring",
                    props.activeTab === tab.id
                      ? "bg-background text-foreground shadow-sm"
                      : "text-muted-foreground",
                  )}
                  onClick={() => props.onChangeTab(tab.id)}
                >
                  {tab.label}
                  <span className="ml-2 font-mono text-xs tabular-nums text-muted-foreground">
                    {props.counts[tab.id]}
                  </span>
                </button>
              ))}
            </div>
            <div className="flex items-center gap-2">
              {props.canCreateRequest ? (
                <Button
                  size="sm"
                  variant="default"
                  onClick={props.onOpenCreateRequest}
                >
                  New Request
                </Button>
              ) : null}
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
              placeholder="e.g. request id, customer, status…"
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
              placeholder="e.g. execution id or current step…"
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
          <tr className="text-xs uppercase tracking-[0.16em] text-muted-foreground">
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
              Rev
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
                <span className="block max-w-[18rem] truncate">
                  {request.requestId}
                </span>
              </td>
              <td
                className="border-b border-border py-3 pr-4 text-muted-foreground"
                translate="no"
              >
                <span className="block max-w-[14rem] truncate">
                  {currentStep(request)}
                </span>
              </td>
              <td className="border-b border-border py-3 pr-4 font-mono text-xs tabular-nums text-muted-foreground">
                {request.workflowCommitHash}
              </td>
              <td className="border-b border-border py-3 pr-4 font-mono text-xs tabular-nums text-muted-foreground">
                {formatDateTime(request.createdAt)}
              </td>
              <td className="border-b border-border py-3 pr-4 font-mono text-xs tabular-nums text-muted-foreground">
                {formatDateTime(request.updatedAt)}
              </td>
              <td
                className="border-b border-border py-3 pr-4 text-muted-foreground"
                translate="no"
              >
                <span className="block max-w-[12rem] truncate">
                  {businessKey(request)}
                </span>
              </td>
              <td className="border-b border-border py-3 text-right font-mono text-xs tabular-nums text-muted-foreground">
                {request.revision}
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
    <div className="absolute inset-0 z-20 grid place-items-center overscroll-contain bg-background/75 p-4 backdrop-blur-md">
      <Card
        role="dialog"
        aria-modal="true"
        aria-label={props.title}
        className={`max-h-[88vh] w-full overflow-hidden rounded-3xl border-border bg-card text-card-foreground shadow-2xl ${props.wide ? "max-w-5xl" : "max-w-2xl"}`}
      >
        <div className="flex items-center justify-between gap-4 border-b border-border bg-muted/25 px-5 py-4">
          <h2 className="text-base font-semibold tracking-tight">
            {props.title}
          </h2>
          <Button
            variant="ghost"
            size="sm"
            aria-label={`Close ${props.title}`}
            onClick={props.onClose}
          >
            Close
          </Button>
        </div>
        <div className="max-h-[calc(88vh-4.5rem)] space-y-4 overflow-y-auto p-5 md:p-6">
          {props.children}
        </div>
      </Card>
    </div>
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
      <div className="grid gap-4 lg:grid-cols-[minmax(0,1.1fr)_minmax(18rem,0.9fr)]">
        <div className="space-y-3">
          <label className="space-y-1.5 text-xs font-medium text-muted-foreground">
            Payload
            <Textarea
              className="min-h-[22rem] font-mono text-xs leading-5"
              spellCheck={false}
              value={props.body}
              onChange={(event) => props.onChangeBody(event.target.value)}
            />
          </label>
          {props.error ? (
            <div className="rounded-lg border border-destructive/40 bg-destructive/10 px-3 py-2 text-sm text-destructive">
              {props.error}
            </div>
          ) : null}
          <div className="flex flex-wrap justify-end gap-2">
            <Button
              type="button"
              variant="secondary"
              disabled={props.isPending}
              onClick={props.onUseExample}
            >
              Example
            </Button>
            <Button
              type="button"
              disabled={props.isPending}
              onClick={props.onSubmit}
            >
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
      <div
        className={cn(
          "overflow-hidden rounded-2xl border bg-muted/20",
          request.incident ? "border-amber-500/40" : "border-border",
        )}
      >
        <div className="flex flex-wrap items-center justify-between gap-3 border-b border-border bg-background/65 px-4 py-3">
          <RequestStateBadge request={request} />
          <span className="font-mono text-xs tabular-nums text-muted-foreground">
            Updated {formatDateTime(request.updatedAt)}
          </span>
        </div>
        <div className="space-y-4 p-4">
          <div>
            <h3 className="text-xl font-semibold tracking-tight text-pretty">
              Request <span translate="no">{shortId(request.requestId)}</span>
            </h3>
            <p className="mt-1 max-w-2xl text-sm leading-6 text-muted-foreground">
              {describeRequestState(request, step, key)}
            </p>
          </div>
          <div className="grid gap-3 md:grid-cols-3">
            <SummaryMetric label="Current Step" value={step} />
            <SummaryMetric label="Customer" value={key} />
            <SummaryMetric
              label="Started"
              value={formatDateTime(request.createdAt)}
            />
          </div>
        </div>
      </div>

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
      <div className="rounded-lg border border-border bg-muted/20 p-4">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-0">
            <div className="text-xs font-semibold uppercase tracking-[0.22em] text-muted-foreground">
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
      </div>

      <InfoCard title="Block Summary" meta={props.block.id}>
        <div className="grid gap-3 md:grid-cols-2">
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
    <div className="divide-y divide-border overflow-hidden rounded-xl border border-border bg-background/65">
      {props.routes.map((route) => (
        <div key={route.id || route.to} className="space-y-2 px-3 py-2.5">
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
              <time className="font-mono text-xs tabular-nums text-muted-foreground">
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
  const tone =
    props.tone === "warning"
      ? "border-amber-500/40 bg-amber-500/10 text-foreground"
      : "border-border bg-muted/40 text-foreground";
  return (
    <div className={`space-y-3 rounded-2xl border p-4 text-sm ${tone}`}>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <div className="text-xs font-semibold uppercase tracking-[0.22em] text-muted-foreground">
          {props.title}
        </div>
        {props.meta ? (
          <span
            className="rounded-full border border-border bg-background px-2 py-1 font-mono text-[11px] tabular-nums text-muted-foreground"
            translate="no"
          >
            {props.meta}
          </span>
        ) : null}
      </div>
      {props.children}
    </div>
  );
}

function SummaryMetric(props: { label: string; value: string }) {
  return (
    <div className="rounded-xl border border-border bg-background/70 px-3 py-3">
      <div className="text-[11px] font-semibold uppercase tracking-[0.2em] text-muted-foreground">
        {props.label}
      </div>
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
    <details className="group rounded-2xl border border-dashed border-border bg-muted/20">
      <summary className="cursor-pointer list-none px-4 py-3 text-sm font-medium text-muted-foreground transition-colors hover:text-foreground focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background">
        <span>{props.title}</span>
        <span className="ml-2 text-xs text-muted-foreground group-open:hidden">
          Show
        </span>
        <span className="ml-2 hidden text-xs text-muted-foreground group-open:inline">
          Hide
        </span>
      </summary>
      <div className="space-y-3 border-t border-border p-4">
        {props.children}
      </div>
    </details>
  );
}

function TokenList(props: { tokens: FlowToken[] }) {
  return (
    <div className="divide-y divide-border overflow-hidden rounded-xl border border-border bg-background/65">
      {props.tokens.map((token) => (
        <div
          key={token.requestId}
          className="flex items-center justify-between gap-3 px-3 py-2.5"
        >
          <div className="min-w-0">
            <div className="font-medium" translate="no">
              Request {shortId(token.requestId)}
            </div>
            <div className="mt-0.5 font-mono text-xs tabular-nums text-muted-foreground">
              {formatDateTime(token.updatedAt)}
            </div>
            {token.wakeUpAt ? (
              <div className="mt-0.5 font-mono text-xs tabular-nums text-muted-foreground">
                wake {formatDateTime(token.wakeUpAt)}
              </div>
            ) : null}
            {typeof token.attempts === "number" && token.attempts > 0 ? (
              <div className="mt-0.5 font-mono text-xs tabular-nums text-muted-foreground">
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
    <div className="rounded-lg border border-border bg-muted/40 px-3 py-2 text-xs">
      <div className="uppercase tracking-[0.2em] text-muted-foreground">
        {props.label}
      </div>
      <div className="mt-1 break-all text-sm text-foreground" translate="no">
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
