import type { ReactNode } from "react";

import { FlowPanel } from "./flow-panel";
import { JobsPanel } from "./jobs-panel";
import { Empty } from "./operator-components";
import { OperatorDialog } from "./operator-dialog";
import {
  BlockDetailsPanel,
  RequestDetailsPanel,
} from "./request-details-panel";
import { RuntimeHeader } from "./runtime-header";
import { SyncErrorToast } from "./sync-error-toast";
import { useOperatorRuntime } from "./use-operator-runtime";
import { useRequestSelection } from "./use-request-selection";

export function ConsolePage() {
  const selection = useRequestSelection();
  const operator = useOperatorRuntime({
    detailRequestId: selection.detailRequestId,
  });
  const selectedBlock = operator.workflow?.blocks.find(
    (block) => block.id === selection.selectedBlockId,
  );
  const detailRequest = operator.detailRequest;

  return (
    <ConsoleShell operator={operator}>
      <FlowPanel
        workflow={operator.workflow}
        tokens={operator.tokens}
        onSelectBlock={selection.openBlockDetails}
        requests={{
          activeTab: operator.requestTab,
          counts: operator.counts,
          requests: operator.visibleRequests,
          isLoading: operator.pagedRequests.isLoading,
          total: operator.pagedRequests.data?.total ?? 0,
          page: operator.pagedRequests.data?.page ?? operator.requestPage,
          pageSize: operator.pagedRequests.data?.pageSize ?? 30,
          requestFilter: operator.requestFilter,
          onChangeTab: operator.changeRequestTab,
          onChangeRequestFilter: operator.changeRequestFilter,
          onChangePage: operator.setRequestPage,
          onOpenDetails: selection.openRequestDetails,
        }}
      />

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
    </ConsoleShell>
  );
}

export function JobsPage() {
  const operator = useOperatorRuntime({ detailRequestId: "" });

  return (
    <ConsoleShell operator={operator} scroll>
      <JobsPanel
        jobs={operator.jobs.data ?? []}
        isLoading={operator.jobs.isLoading}
      />
    </ConsoleShell>
  );
}

type OperatorRuntime = ReturnType<typeof useOperatorRuntime>;

export function ConsoleShell(props: {
  operator: OperatorRuntime;
  children: ReactNode;
  scroll?: boolean;
}) {
  return (
    <div className="flex h-svh min-h-0 flex-col overflow-hidden bg-muted/20">
      <RuntimeHeader
        selectedWorkflowId={props.operator.selectedWorkflowId}
        workflowOptions={props.operator.workflowOptions}
        onChangeWorkflowId={props.operator.changeWorkflowId}
      />
      <SyncErrorToast notice={props.operator.syncErrorNotice} />
      <main
        className={
          props.scroll
            ? "min-h-0 flex-1 overflow-auto p-3 lg:p-4"
            : "min-h-0 flex-1 overflow-hidden p-3 lg:p-4"
        }
      >
        {props.children}
      </main>
    </div>
  );
}
