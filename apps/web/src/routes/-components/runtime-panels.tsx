import { Link } from "@tanstack/react-router";

import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";

import type { RequestCounts } from "./operator-state";
import type { RequestEvent, RuntimeSummary } from "./types";

import { Empty, RuntimeStream, SummaryMetric } from "./operator-components";
import {
  formatDateTime,
  friendlyEventTitle,
  shortCommitHash,
} from "./operator-state";

export function TopicsPanel(props: {
  runtime?: RuntimeSummary;
  counts: RequestCounts;
}) {
  const workflow = props.runtime?.workflowDefinition;
  const status = props.runtime?.workflowStatus;
  const validationIssues = status?.validationIssues ?? [];

  return (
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
              value={String(props.runtime?.recentEvents.length ?? 0)}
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
              <div className="font-medium text-destructive">Runtime error</div>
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
  );
}

export function LogsPanel(props: {
  runtime?: RuntimeSummary;
  events: RequestEvent[];
}) {
  const workflow = props.runtime?.workflowDefinition;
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
