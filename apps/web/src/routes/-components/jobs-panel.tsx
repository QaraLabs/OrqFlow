import { Badge } from "@/components/ui/badge";
import { Card, CardContent, CardHeader } from "@/components/ui/card";
import { Skeleton } from "@/components/ui/skeleton";
import {
  Table,
  TableBody,
  TableCell,
  TableHead,
  TableHeader,
  TableRow,
} from "@/components/ui/table";

import type { ServiceJob } from "./types";

import { CopyableText, Empty, SummaryMetric } from "./operator-components";
import { formatDateTime } from "./operator-state";

export function JobsPanel(props: { jobs: ServiceJob[]; isLoading: boolean }) {
  const summary = summarizeJobs(props.jobs);

  return (
    <div className="space-y-3">
      <Card>
        <CardHeader>
          <div className="flex flex-wrap items-start justify-between gap-3">
            <div>
              <h1 className="leading-none font-semibold">Service Jobs</h1>
              <p className="text-sm text-muted-foreground">
                Leased and queued service work across operator topics.
              </p>
            </div>
            <Badge variant="outline">{props.jobs.length} jobs</Badge>
          </div>
        </CardHeader>
        <CardContent>
          <div className="grid gap-x-6 md:grid-cols-4">
            <SummaryMetric
              label="Available"
              value={String(summary.available)}
            />
            <SummaryMetric label="Leased" value={String(summary.leased)} />
            <SummaryMetric label="Failed" value={String(summary.failed)} />
            <SummaryMetric label="Workers" value={String(summary.workers)} />
          </div>
        </CardContent>
      </Card>

      <Card>
        <CardHeader>
          <h2 className="leading-none font-semibold">Recent Queue</h2>
          <p className="text-sm text-muted-foreground">
            Latest jobs ordered by backend recency.
          </p>
        </CardHeader>
        <CardContent>
          <JobsTable jobs={props.jobs} isLoading={props.isLoading} />
        </CardContent>
      </Card>
    </div>
  );
}

function JobsTable(props: { jobs: ServiceJob[]; isLoading: boolean }) {
  if (props.isLoading) {
    return (
      <div className="space-y-2">
        {Array.from({ length: 5 }).map((_, index) => (
          <Skeleton key={index} className="h-10 w-full" />
        ))}
      </div>
    );
  }

  if (props.jobs.length === 0) {
    return <Empty text="No service jobs in the current queue." />;
  }

  return (
    <div className="overflow-x-auto">
      <Table className="min-w-[980px]">
        <TableHeader className="sticky top-0 z-10 bg-card/95 backdrop-blur">
          <TableRow>
            <TableHead className="w-28">Status</TableHead>
            <TableHead>Job</TableHead>
            <TableHead>Topic</TableHead>
            <TableHead>Worker</TableHead>
            <TableHead>Attempt</TableHead>
            <TableHead>Available</TableHead>
            <TableHead>Lease Expires</TableHead>
            <TableHead>Request</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {props.jobs.map((job) => (
            <TableRow key={job.idempotencyKey}>
              <TableCell>
                <JobStatusBadge status={job.status} />
              </TableCell>
              <TableCell className="max-w-56">
                <CopyableText
                  value={job.idempotencyKey}
                  shortValue={shortJobId(job.idempotencyKey)}
                  expandable
                  className="font-mono text-xs tabular-nums"
                />
              </TableCell>
              <TableCell className="font-mono text-xs text-muted-foreground">
                {job.topic}
              </TableCell>
              <TableCell className="font-mono text-xs text-muted-foreground">
                {job.workerId || "unleased"}
              </TableCell>
              <TableCell className="font-mono text-xs text-muted-foreground tabular-nums">
                {job.attempt}
              </TableCell>
              <TableCell className="font-mono text-xs text-muted-foreground tabular-nums">
                {formatDateTime(job.availableAt)}
              </TableCell>
              <TableCell className="font-mono text-xs text-muted-foreground tabular-nums">
                {job.leaseExpiresAt
                  ? formatDateTime(job.leaseExpiresAt)
                  : "n/a"}
              </TableCell>
              <TableCell className="max-w-56">
                <CopyableText
                  value={job.requestId}
                  shortValue={shortJobId(job.requestId)}
                  expandable
                  className="font-mono text-xs tabular-nums"
                />
              </TableCell>
            </TableRow>
          ))}
        </TableBody>
      </Table>
    </div>
  );
}

function JobStatusBadge(props: { status: ServiceJob["status"] }) {
  const variant =
    props.status === "failed"
      ? "destructive"
      : props.status === "leased"
        ? "secondary"
        : "outline";

  return <Badge variant={variant}>{props.status}</Badge>;
}

function summarizeJobs(jobs: ServiceJob[]) {
  const workers = new Set<string>();
  let available = 0;
  let leased = 0;
  let failed = 0;

  for (const job of jobs) {
    if (job.status === "available") {
      available += 1;
    } else if (job.status === "leased") {
      leased += 1;
    } else if (job.status === "failed") {
      failed += 1;
    }
    if (job.workerId) {
      workers.add(job.workerId);
    }
  }

  return { available, leased, failed, workers: workers.size };
}

function shortJobId(value: string) {
  return value.length > 16
    ? `${value.slice(0, 8)}...${value.slice(-4)}`
    : value;
}

export { shortJobId, summarizeJobs };
