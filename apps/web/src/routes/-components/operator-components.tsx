import type { ReactNode } from "react";

import { Check, ChevronDown, ChevronUp, Copy } from "lucide-react";
import { useEffect, useRef, useState } from "react";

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
        className={`max-h-[88vh] w-full overflow-hidden py-0 ${props.wide ? "max-w-5xl" : "max-w-3xl"}`}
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

export function SummaryMetric(props: { label: string; value: string }) {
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

export function TechnicalDetails(props: {
  title: string;
  children: ReactNode;
}) {
  return (
    <details className="group rounded-lg bg-muted/20 p-3">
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

export function CopyableText(props: {
  value: string;
  displayValue?: string;
  shortValue?: string;
  expandable?: boolean;
  className?: string;
  buttonClassName?: string;
}) {
  const [copied, setCopied] = useState(false);
  const [expanded, setExpanded] = useState(false);

  const canExpand =
    props.expandable &&
    Boolean(props.shortValue) &&
    props.shortValue !== props.displayValue &&
    props.shortValue !== props.value;
  const displayValue = props.displayValue ?? props.value;
  const visibleValue = expanded || !canExpand ? displayValue : props.shortValue;

  useEffect(() => {
    if (!copied) {
      return;
    }
    const timeoutId = window.setTimeout(() => setCopied(false), 1200);
    return () => window.clearTimeout(timeoutId);
  }, [copied]);

  async function copyValue() {
    if (!props.value) {
      return;
    }
    await navigator.clipboard.writeText(props.value);
    setCopied(true);
  }

  return (
    <div className={cn("flex min-w-0 items-center gap-1.5", props.className)}>
      <button
        type="button"
        className={cn(
          "min-w-0 cursor-copy text-left transition-colors hover:text-foreground focus-visible:ring-2 focus-visible:ring-ring focus-visible:ring-offset-2 focus-visible:ring-offset-background focus-visible:outline-none",
          props.buttonClassName,
        )}
        title="Click to copy"
        onClick={() => {
          void copyValue();
        }}
      >
        <span className="block truncate" translate="no">
          {visibleValue}
        </span>
      </button>
      {canExpand ? (
        <Button
          type="button"
          size="icon"
          variant="ghost"
          className="h-6 w-6 shrink-0"
          aria-label={expanded ? "Collapse value" : "Expand value"}
          title={expanded ? "Collapse value" : "Expand value"}
          onClick={() => setExpanded((current) => !current)}
        >
          {expanded ? (
            <ChevronUp className="h-3.5 w-3.5" />
          ) : (
            <ChevronDown className="h-3.5 w-3.5" />
          )}
        </Button>
      ) : null}
      <Button
        type="button"
        size="icon"
        variant="ghost"
        className="h-6 w-6 shrink-0"
        aria-label="Copy value"
        title={copied ? "Copied" : "Copy value"}
        onClick={() => {
          void copyValue();
        }}
      >
        {copied ? (
          <Check className="h-3.5 w-3.5" />
        ) : (
          <Copy className="h-3.5 w-3.5" />
        )}
      </Button>
    </div>
  );
}

export function useVerticalResize(input: {
  defaultHeight: number;
  minHeight: number;
  maxHeight: number;
}) {
  const [height, setHeight] = useState(input.defaultHeight);
  const resizeState = useRef<{ startY: number; startHeight: number } | null>(
    null,
  );

  useEffect(() => {
    function handlePointerMove(event: PointerEvent) {
      if (!resizeState.current) {
        return;
      }
      const deltaY = resizeState.current.startY - event.clientY;
      const nextHeight = resizeState.current.startHeight + deltaY;
      setHeight(
        Math.min(input.maxHeight, Math.max(input.minHeight, nextHeight)),
      );
    }

    function handlePointerUp() {
      resizeState.current = null;
    }

    window.addEventListener("pointermove", handlePointerMove);
    window.addEventListener("pointerup", handlePointerUp);
    return () => {
      window.removeEventListener("pointermove", handlePointerMove);
      window.removeEventListener("pointerup", handlePointerUp);
    };
  }, [input.maxHeight, input.minHeight]);

  function startResize(event: React.PointerEvent<HTMLElement>) {
    resizeState.current = {
      startY: event.clientY,
      startHeight: height,
    };
  }

  return {
    height,
    startResize,
  };
}

export function KV(props: {
  label: string;
  value: string;
  displayValue?: string;
  shortValue?: string;
  expandable?: boolean;
  description?: string;
}) {
  return (
    <div className="min-w-0 rounded-md bg-muted/25 p-3 text-xs">
      <div className="text-muted-foreground" title={props.description}>
        {props.label}
      </div>
      <CopyableText
        value={props.value}
        displayValue={props.displayValue}
        shortValue={props.shortValue}
        expandable={props.expandable}
        className="mt-1"
        buttonClassName="text-sm break-all text-foreground"
      />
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
