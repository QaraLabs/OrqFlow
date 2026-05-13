import type { CSSProperties } from "react";

import { SidebarInset, SidebarProvider } from "@/components/ui/sidebar";
import { REQUEST_PAGE_SIZE } from "@/lib/api/operator";

import type { OperatorView } from "./request-sidebar";

import { CreateRequestPanel } from "./create-request-panel";
import { FlowPanel } from "./flow-panel";
import { Empty } from "./operator-components";
import { OperatorDialog } from "./operator-dialog";
import {
  RequestDetailsPanel,
  BlockDetailsPanel,
} from "./request-details-panel";
import { RequestSidebar } from "./request-sidebar";
import { RuntimeHeader } from "./runtime-header";
import { LogsPanel, TopicsPanel } from "./runtime-panels";
import { SyncErrorToast } from "./sync-error-toast";
import { useOperatorRuntime } from "./use-operator-runtime";
import { useRequestSelection } from "./use-request-selection";

export function ConsolePage(props: { view?: OperatorView } = {}) {
  const view = props.view ?? "instances";
  const selection = useRequestSelection();
  const operator = useOperatorRuntime({
    detailRequestId: selection.detailRequestId,
    isCreateRequestOpen: selection.modal === "create-request",
    onRequestCreated: selection.openRequestDetails,
  });
  const selectedBlock = operator.workflow?.blocks.find(
    (block) => block.id === selection.selectedBlockId,
  );
  const detailRequest = operator.detailRequest;

  function openCreateRequest() {
    operator.prepareCreateRequest();
    selection.openCreateRequest();
  }

  return (
    <SidebarProvider
      style={
        {
          "--sidebar-width": "18rem",
          "--header-height": "3.25rem",
        } as CSSProperties
      }
    >
      <RequestSidebar
        runtime={operator.runtime.data}
        counts={operator.counts}
        activeCommitHash={operator.effectiveWorkflowCommitHashFilter}
        commitOptions={operator.commitOptions}
        canCreateRequest={Boolean(
          operator.runtime.data?.operatorCreateRequestsEnabled,
        )}
        activeView={view}
        onChangeWorkflowCommitHash={operator.changeWorkflowCommitHash}
        onOpenCreateRequest={openCreateRequest}
      />
      <SidebarInset className="h-svh overflow-hidden md:h-[calc(100svh-1rem)]">
        <RuntimeHeader
          runtime={operator.runtime.data}
          activeCommitHash={operator.effectiveWorkflowCommitHashFilter}
        />
        <SyncErrorToast notice={operator.syncErrorNotice} />
        <main
          className={
            view === "instances"
              ? "@container/main min-h-0 flex-1 overflow-hidden bg-muted/20"
              : "@container/main min-h-0 flex-1 overflow-auto bg-muted/20"
          }
        >
          <div className="flex h-full min-h-0 flex-col gap-3 p-3 lg:p-4">
            {view === "instances" ? (
              <FlowPanel
                workflow={operator.workflow}
                tokens={operator.tokens}
                now={operator.runtime.data?.system.now}
                isWorkbenchOpen={operator.isWorkbenchOpen}
                onSelectBlock={selection.openBlockDetails}
                onShowWorkbench={() => operator.setIsWorkbenchOpen(true)}
                requestSidebar={{
                  activeTab: operator.requestTab,
                  counts: operator.counts,
                  requests: operator.visibleRequests,
                  isLoading: operator.pagedRequests.isLoading,
                  total: operator.pagedRequests.data?.total ?? 0,
                  page:
                    operator.pagedRequests.data?.page ?? operator.requestPage,
                  pageSize:
                    operator.pagedRequests.data?.pageSize ?? REQUEST_PAGE_SIZE,
                  requestFilter: operator.requestFilter,
                  executionFilter: operator.executionFilter,
                  onChangeTab: operator.changeRequestTab,
                  onChangeRequestFilter: operator.changeRequestFilter,
                  onChangeExecutionFilter: operator.changeExecutionFilter,
                  onChangePage: operator.setRequestPage,
                  onOpenDetails: selection.openRequestDetails,
                  onHide: () => operator.setIsWorkbenchOpen(false),
                }}
              />
            ) : (
              <div className="grid gap-3 xl:grid-cols-[minmax(0,0.85fr)_minmax(32rem,1.15fr)]">
                <TopicsPanel
                  runtime={operator.runtime.data}
                  counts={operator.counts}
                />
                <LogsPanel
                  runtime={operator.runtime.data}
                  events={operator.runtime.data?.recentEvents ?? []}
                />
              </div>
            )}
          </div>
        </main>

        <OperatorDialog
          title="Request Details"
          open={selection.modal === "request-details"}
          wide
          onClose={selection.closeRequestDetails}
        >
          {detailRequest ? (
            <RequestDetailsPanel
              request={detailRequest}
              isPending={operator.isRequestActionPending}
              onRestart={() => operator.restartRequest(detailRequest)}
              onCancel={() => operator.cancelRequest(detailRequest)}
              onSendMessage={(executionId, topic) =>
                operator.sendRequestMessage(detailRequest, executionId, topic)
              }
            />
          ) : (
            <Empty text="Loading Request Details..." />
          )}
        </OperatorDialog>

        <OperatorDialog
          title="New Request"
          open={selection.modal === "create-request"}
          wide
          onClose={selection.closeModal}
        >
          <CreateRequestPanel
            body={operator.createRequestBody}
            error={operator.createRequestError}
            validation={operator.createRequestValidation}
            isPending={operator.createRequest.isPending}
            schema={operator.workflow?.entry?.schema}
            randomExample={operator.randomRequestExample}
            onChangeBody={operator.setCreateRequestBody}
            onUseRandom={operator.useRandomCreateRequest}
            onSubmit={operator.submitCreateRequest}
          />
        </OperatorDialog>

        <OperatorDialog
          title={selectedBlock?.title ?? "Block"}
          open={selection.modal === "block"}
          wide
          onClose={selection.closeModal}
        >
          {selectedBlock ? (
            <BlockDetailsPanel
              block={selectedBlock}
              tokens={operator.tokens.filter(
                (token) => token.blockId === selectedBlock.id,
              )}
            />
          ) : null}
        </OperatorDialog>
      </SidebarInset>
    </SidebarProvider>
  );
}

export function RuntimePage() {
  return <ConsolePage view="runtime" />;
}
