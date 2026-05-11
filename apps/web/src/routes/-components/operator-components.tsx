import type { ReactNode } from "react";

import { Button } from "@/components/ui/button";
import { Card } from "@/components/ui/card";
import { cn } from "@/lib/utils";

import type { Request, RequestEvent } from "./types";

import {
  formatDateTime,
  friendlyEventTitle,
  isIncidentRequest,
  isTerminalRequest,
  recentEvents,
} from "./operator-state";

export function ModalFrame(props: {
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

export function RuntimeStream(props: { events: RequestEvent[] }) {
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

export function CompactTimeline(props: { events: RequestEvent[] }) {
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

export function InfoCard(props: {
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
        <div className="text-xs font-semibold tracking-[0.22em] text-muted-foreground uppercase">
          {props.title}
        </div>
        {props.meta ? (
          <span
            className="rounded-full border border-border bg-background px-2 py-1 font-mono text-[11px] text-muted-foreground tabular-nums"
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

export function SummaryMetric(props: { label: string; value: string }) {
  return (
    <div className="rounded-xl border border-border bg-background/70 px-3 py-3">
      <div className="text-[11px] font-semibold tracking-[0.2em] text-muted-foreground uppercase">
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

export function TechnicalDetails(props: {
  title: string;
  children: ReactNode;
}) {
  return (
    <details className="group rounded-2xl border border-dashed border-border bg-muted/20">
      <summary className="cursor-pointer list-none px-4 py-3 text-sm font-medium text-muted-foreground transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background focus-visible:outline-none">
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

export function KV(props: { label: string; value: string }) {
  return (
    <div className="rounded-lg border border-border bg-muted/40 px-3 py-2 text-xs">
      <div className="tracking-[0.2em] text-muted-foreground uppercase">
        {props.label}
      </div>
      <div className="mt-1 text-sm break-all text-foreground" translate="no">
        {props.value}
      </div>
    </div>
  );
}

export function Stack(props: { children: ReactNode }) {
  return <div className="space-y-3">{props.children}</div>;
}

export function Empty(props: { text: string }) {
  return (
    <div className="rounded-lg border border-dashed border-border p-4 text-sm text-muted-foreground">
      {props.text}
    </div>
  );
}

export function RequestStateBadge(props: { request: Request }) {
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
