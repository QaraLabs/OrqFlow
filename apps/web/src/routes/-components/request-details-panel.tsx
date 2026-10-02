import { RefreshCcw, XCircle } from "lucide-react";
import { useState } from "react";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogClose,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import { cn } from "@/lib/utils";

import type { FlowToken } from "./flow-canvas";
import type { Request, WorkflowBlock } from "./types";

import { blockKindLabel } from "./block-metadata";
import { MessageComposer } from "./message-composer";
import {
  CompactTimeline,
  InfoCard,
  KV,
  RequestStateBadge,
  Stack,
  SummaryMetric,
  TechnicalDetails,
} from "./operator-components";
import {
  businessKey,
  currentStep,
  describeRequestState,
  displayWorkflowVersion,
  formatDateTime,
  isTerminalRequest,
  recentEvents,
  shortId,
} from "./operator-state";

export function RequestDetailsPanel(props: {
  request: Request;
  isPending: boolean;
  onRestart: () => void;
  onCancel: () => void;
  onSendMessage: (
    executionId: string,
    topic: string,
    payload: Record<string, unknown>,
  ) => Promise<unknown>;
}) {
  const request = props.request;
  const canCancel = !isTerminalRequest(request);
  const events = request.events ?? [];
  const step = currentStep(request);
  const key = businessKey(request);

  type RequestCancelActionProps = {
    label: string;
    isPending: boolean;
    onCancel: () => void;
  };

  function RequestCancelAction(actionProps: RequestCancelActionProps) {
    const [open, setOpen] = useState(false);
    return (
      <Dialog open={open} onOpenChange={setOpen}>
        <DialogTrigger asChild>
          <Button
            variant="destructive"
            disabled={!canCancel || actionProps.isPending}
            aria-label={`Open cancel confirmation for request ${request.requestId}`}
          >
            <XCircle className="mr-2 h-4 w-4" />
            {actionProps.label}
          </Button>
        </DialogTrigger>
        <DialogContent>
          <DialogHeader>
            <DialogTitle>Cancel request?</DialogTitle>
            <DialogDescription>
              This stops unfinished work for this request.
            </DialogDescription>
          </DialogHeader>
          <DialogFooter>
            <DialogClose asChild>
              <Button
                variant="outline"
                onClick={() => setOpen(false)}
                aria-label="Dismiss cancel confirmation"
              >
                Keep request
              </Button>
            </DialogClose>
            <Button
              variant="destructive"
              disabled={actionProps.isPending}
              aria-label={`Confirm cancel request ${request.requestId}`}
              onClick={() => {
                setOpen(false);
                actionProps.onCancel();
              }}
            >
              Cancel request
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    );
  }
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
              <RequestCancelAction
                label="Cancel"
                isPending={props.isPending}
                onCancel={props.onCancel}
              />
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
            <RequestCancelAction
              label="Cancel Request"
              isPending={props.isPending}
              onCancel={props.onCancel}
            />
          </div>
        </InfoCard>
      ) : null}

      <MessageComposer
        key={request.requestId}
        executions={request.activeExecutions}
        isPending={props.isPending}
        onSend={props.onSendMessage}
      />

      <InfoCard
        title="Recent Activity"
        meta={events.length > 5 ? `${events.length} total events` : undefined}
      >
        <CompactTimeline events={recentEvents(events, 5)} />
      </InfoCard>

      <TechnicalDetails title="Technical Details">
        <div className="grid gap-3 md:grid-cols-2">
          <KV label="Request ID" value={request.requestId} />
          <KV
            label="Workflow Commit"
            value={request.workflowCommitHash}
            displayValue={request.workflowCommitHash}
            shortValue={displayWorkflowVersion(request)}
            expandable
          />
          <KV label="Status" value={request.status} />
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

export function BlockDetailsPanel(props: {
  block: WorkflowBlock;
  tokens: FlowToken[];
}) {
  const incidentCount = props.tokens
    .filter((token) => token.tone === "incident")
    .reduce((total, token) => total + (token.count ?? 1), 0);
  const activeCount =
    props.tokens.reduce((total, token) => total + (token.count ?? 1), 0) -
    incidentCount;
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
          {props.block.sourceKind ? (
            <SummaryMetric
              label="Source"
              value={props.block.sourceKind.toUpperCase()}
            />
          ) : null}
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

      {props.block.position && props.block.sourceKind ? (
        <InfoCard title="BPMN Details">
          <div className="grid gap-3 md:grid-cols-2">
            <KV label="Source element ID" value={props.block.id} />
            <KV label="Source element type" value={props.block.sourceKind} />
            {props.block.parentId ? (
              <KV label="Subprocess" value={props.block.parentId} />
            ) : null}
            {props.block.childStart ? (
              <KV label="Child start" value={props.block.childStart} />
            ) : null}
          </div>
          {props.block.inputMappings?.length ? (
            <MappingDetails
              title="Input mappings"
              mappings={props.block.inputMappings}
            />
          ) : null}
          {props.block.outputMappings?.length ? (
            <MappingDetails
              title="Output mappings"
              mappings={props.block.outputMappings}
            />
          ) : null}
        </InfoCard>
      ) : null}

      {props.tokens.length > 0 ? (
        <InfoCard
          title="Activity Here"
          meta={`${activeCount + incidentCount} tokens`}
        >
          {props.tokens.some((token) => token.count !== undefined) ? (
            <p className="text-sm text-muted-foreground">
              {activeCount} active or waiting · {incidentCount} incident. Use
              the request list to inspect individual executions.
            </p>
          ) : (
            <TokenList tokens={props.tokens} />
          )}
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

function MappingDetails(props: {
  title: string;
  mappings: NonNullable<WorkflowBlock["inputMappings"]>;
}) {
  return (
    <section className="space-y-2">
      <h4 className="text-xs font-medium text-muted-foreground">
        {props.title}
      </h4>
      <pre className="max-h-48 overflow-auto rounded-lg bg-background p-3 text-xs text-muted-foreground">
        {JSON.stringify(props.mappings, null, 2)}
      </pre>
    </section>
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

function TokenList(props: { tokens: FlowToken[] }) {
  return (
    <div className="grid gap-2">
      {props.tokens.map((token) => (
        <div
          key={`${token.requestId}:${token.executionId ?? token.tone}`}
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
