import { useDeferredValue, useEffect, useMemo, useState } from "react";

import { Button } from "@/components/ui/button";
import { Textarea } from "@/components/ui/textarea";
import { FlowCanvas } from "./flow-canvas";
import { useOperatorActions } from "./operator-actions";
import {
  Empty,
  InfoCard,
  ModalFrame,
  RuntimeStream,
  Stack,
  TechnicalDetails,
} from "./operator-components";
import { useOperatorQueries } from "./operator-queries";
import {
  buildFlowTokens,
  buildRequestCounts,
  buildWorkflowCommitOptions,
  filterRequestsByWorkflowCommitHash,
  formatJSON,
  REQUEST_PAGE_SIZE,
  shortCommitHash,
  type RequestTab,
} from "./operator-state";
import { BlockDetails, RequestDetails } from "./request-details";
import {
  FloatingToolbar,
  RequestWorkbench,
  WorkbenchToggle,
} from "./request-workbench";
import type { Modal } from "./types";

export function ConsolePage() {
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

  const runtimePreview = useOperatorQueries({
    requestTab,
    requestFilter: requestFilterDeferred,
    executionFilter: executionFilterDeferred,
    workflowCommitHash: workflowCommitHashFilter || "all",
    requestPage,
    detailRequestId,
  });
  const allRequests = useMemo(
    () => runtimePreview.requests.data ?? [],
    [runtimePreview.requests.data],
  );
  const commitOptions = useMemo(
    () => buildWorkflowCommitOptions(allRequests, runtimePreview.runtime.data),
    [allRequests, runtimePreview.runtime.data],
  );
  useEffect(() => {
    if (workflowCommitHashFilter === "" && commitOptions.length > 0) {
      setWorkflowCommitHashFilter(commitOptions[0]);
    }
  }, [commitOptions, workflowCommitHashFilter]);

  const effectiveWorkflowCommitHashFilter =
    workflowCommitHashFilter || commitOptions[0] || "all";
  const queries = runtimePreview;

  const scopedRequests = useMemo(
    () =>
      filterRequestsByWorkflowCommitHash(
        allRequests,
        effectiveWorkflowCommitHashFilter,
      ),
    [allRequests, effectiveWorkflowCommitHashFilter],
  );
  const workflow = queries.runtime.data?.workflowDefinition;
  const requestExample = useMemo(
    () => formatJSON(workflow?.entry?.example ?? {}),
    [workflow],
  );
  const validationIssues =
    queries.runtime.data?.workflowStatus.validationIssues ?? [];
  const selectedBlock = workflow?.blocks?.find(
    (block) => block.id === selectedBlockId,
  );
  const detailRequest =
    queries.requestDetails.data ??
    allRequests.find((request) => request.requestId === detailRequestId);
  const tokens = useMemo(
    () => buildFlowTokens(scopedRequests),
    [scopedRequests],
  );
  const counts = useMemo(
    () => buildRequestCounts(scopedRequests),
    [scopedRequests],
  );
  const visibleRequests = queries.pagedRequests.data?.items ?? [];

  useEffect(() => {
    if (modal !== "create-request") {
      setCreateRequestBody(requestExample);
      setCreateRequestError("");
    }
  }, [modal, requestExample]);

  const { operatorAction, receiveMessage, createRequest } = useOperatorActions({
    detailRequestId,
    onRequestCreated: (requestId) => {
      setRequestTab("active");
      setRequestPage(1);
      setCreateRequestError("");
      openRequestDetails(requestId);
    },
    onCreateError: setCreateRequestError,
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

  const formatWorkflowCommitHash = (commitHash: string) =>
    commitHash === queries.runtime.data?.workflowStatus.commitHash
      ? queries.runtime.data.workflowStatus.shortCommitHash ||
        shortCommitHash(commitHash)
      : shortCommitHash(commitHash);

  return (
    <main className="flex h-screen flex-col overflow-hidden bg-background text-foreground">
      <div className="relative min-h-0 flex-1 px-3 pt-3">
        <FlowCanvas
          blocks={workflow?.blocks ?? []}
          tokens={tokens}
          now={queries.runtime.data?.system.now}
          onSelectBlock={(blockId) => {
            setSelectedBlockId(blockId);
            setModal("block");
          }}
        />

        <FloatingToolbar
          open={isVersionSelectorOpen}
          workflowCommitHashFilter={effectiveWorkflowCommitHashFilter}
          workflowCommitHashOptions={commitOptions}
          formatWorkflowCommitHash={formatWorkflowCommitHash}
          onToggleOpen={() => setIsVersionSelectorOpen((current) => !current)}
          onChangeWorkflowCommitHash={(value) => {
            setWorkflowCommitHashFilter(value);
            setRequestPage(1);
          }}
        />

        {!isWorkbenchOpen ? (
          <WorkbenchToggle
            total={queries.pagedRequests.data?.total ?? 0}
            onOpen={() => setIsWorkbenchOpen(true)}
          />
        ) : null}
      </div>

      {isWorkbenchOpen ? (
        <RequestWorkbench
          activeTab={requestTab}
          counts={counts}
          requests={visibleRequests}
          isLoading={queries.pagedRequests.isLoading}
          total={queries.pagedRequests.data?.total ?? 0}
          page={queries.pagedRequests.data?.page ?? requestPage}
          pageSize={queries.pagedRequests.data?.pageSize ?? REQUEST_PAGE_SIZE}
          requestFilter={requestFilter}
          executionFilter={executionFilter}
          canCreateRequest={Boolean(
            queries.runtime.data?.operatorCreateRequestsEnabled,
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
          <Empty text="Loading Request Details..." />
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
        <RuntimeStream events={queries.runtime.data?.recentEvents ?? []} />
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
