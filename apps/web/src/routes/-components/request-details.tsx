import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { cn } from "@/lib/utils";

import type { FlowToken } from "./flow-canvas";
import type { Request, WorkflowBlock } from "./types";

import { blockKindLabel, blockTopicLabel } from "./block-metadata";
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

export function RequestDetails(props: {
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
          <span className="font-mono text-xs text-muted-foreground tabular-nums">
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
          <KV label="Workflow Commit" value={displayWorkflowVersion(request)} />
          {request.workflowSnapshotId ? (
            <KV label="Snapshot" value={request.workflowSnapshotId} />
          ) : null}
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

export function BlockDetails(props: {
  block: WorkflowBlock;
  tokens: FlowToken[];
}) {
  const incidentCount = props.tokens.filter(
    (token) => token.tone === "incident",
  ).length;
  const activeCount = props.tokens.length - incidentCount;
  const outgoing = props.block.outgoing ?? [];
  const channelLabel = blockTopicLabel(props.block.kind);
  const nextWakeUpAt = props.tokens.find((token) => token.wakeUpAt)?.wakeUpAt;
  return (
    <Stack>
      <div className="rounded-lg border border-border bg-muted/20 p-4">
        <div className="flex flex-wrap items-start justify-between gap-3">
          <div className="min-w-0">
            <div className="text-xs font-semibold tracking-[0.22em] text-muted-foreground uppercase">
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
