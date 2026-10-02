import { useState } from "react";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Field, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "@/components/ui/tabs";
import { useRequestEvents, useSnapshot } from "@/lib/api/operations";

import type { Request } from "./types";

import { RuntimeFlowCanvas } from "./flow-canvas";
import { executionDepth, filterEvents } from "./operations-state";
import { buildFlowTokens, formatDateTime } from "./operator-state";

export function ExecutionDebugger({ request }: { request: Request }) {
  const snapshot = useSnapshot(request.workflowSnapshotId ?? "");
  const [page, setPage] = useState(1);
  const [executionId, setExecutionId] = useState("");
  const [search, setSearch] = useState("");
  const events = useRequestEvents(request.requestId, page);
  const [showValues, setShowValues] = useState(false);
  const execution = request.activeExecutions.find(
    (item) => item.executionId === executionId,
  );
  const visibleEvents = filterEvents(
    events.data?.items ?? [],
    executionId,
    search,
  );

  return (
    <Card>
      <CardHeader>
        <CardTitle>Execution debugger</CardTitle>
        <p className="text-sm text-muted-foreground">
          Inspect the graph pinned to this request, its execution scopes and
          persisted events.
        </p>
      </CardHeader>
      <CardContent>
        {snapshot.error ? (
          <Alert variant="destructive">
            <AlertDescription>{snapshot.error.message}</AlertDescription>
          </Alert>
        ) : null}
        <Tabs defaultValue="graph">
          <TabsList>
            <TabsTrigger value="graph">Pinned graph</TabsTrigger>
            <TabsTrigger value="scopes">Executions & variables</TabsTrigger>
            <TabsTrigger value="events">Event history</TabsTrigger>
          </TabsList>
          <TabsContent value="graph">
            <p className="my-2 text-sm text-muted-foreground">
              Snapshot {request.workflowSnapshotId ?? "unavailable"}
            </p>
            {snapshot.data ? (
              <div className="relative h-[28rem] min-w-0 overflow-hidden">
                <RuntimeFlowCanvas
                  blocks={snapshot.data.definition.blocks}
                  scopes={snapshot.data.definition.scopes}
                  tokens={buildFlowTokens([request])}
                  onSelectBlock={(blockId) =>
                    setExecutionId(
                      request.activeExecutions.find(
                        (item) => item.blockId === blockId,
                      )?.executionId ?? "",
                    )
                  }
                />
              </div>
            ) : (
              <p>
                {snapshot.isLoading
                  ? "Loading pinned graph…"
                  : "Graph unavailable"}
              </p>
            )}
          </TabsContent>
          <TabsContent value="scopes" className="space-y-3">
            <div className="flex flex-wrap gap-2">
              <Button
                size="sm"
                variant={!executionId ? "default" : "outline"}
                onClick={() => setExecutionId("")}
              >
                Process scope
              </Button>
              {request.activeExecutions.map((item) => (
                <Button
                  key={item.executionId}
                  size="sm"
                  variant={
                    executionId === item.executionId ? "default" : "outline"
                  }
                  onClick={() => setExecutionId(item.executionId)}
                >
                  {"↳ ".repeat(executionDepth(item, request.activeExecutions))}
                  {item.blockId} · {item.status}
                  {item.scopeInterruptId ? " · boundary watcher" : ""}
                </Button>
              ))}
            </div>
            {execution ? (
              <p className="text-sm">
                Execution {execution.executionId} · activation{" "}
                {execution.activationSequence ?? 1}
                {execution.parentExecutionId
                  ? ` · parent ${execution.parentExecutionId}`
                  : ""}
              </p>
            ) : null}
            <Button
              size="sm"
              variant="outline"
              onClick={() => setShowValues((value) => !value)}
            >
              {showValues ? "Hide variable values" : "Show variable values"}
            </Button>
            {showValues ? (
              <div className="grid gap-3 md:grid-cols-2">
                <JSONValue label="Process variables" value={request.context} />
                {execution ? (
                  <>
                    <JSONValue
                      label="Local scope"
                      value={execution.localVariables ?? {}}
                    />
                    <JSONValue
                      label="Activity inputs"
                      value={execution.activityVariables ?? {}}
                    />
                  </>
                ) : null}
              </div>
            ) : (
              <p className="text-sm text-muted-foreground">
                Variable values are hidden until requested.
              </p>
            )}
          </TabsContent>
          <TabsContent value="events" className="space-y-3">
            <Field>
              <FieldLabel htmlFor="event-search">
                Filter this page of events
              </FieldLabel>
              <Input
                id="event-search"
                value={search}
                onChange={(event) => setSearch(event.target.value)}
                placeholder="Event type, message or execution ID"
              />
            </Field>
            {executionId ? (
              <Button
                size="sm"
                variant="outline"
                onClick={() => setExecutionId("")}
              >
                Show events from all executions
              </Button>
            ) : null}
            {events.error ? (
              <Alert variant="destructive">
                <AlertDescription>{events.error.message}</AlertDescription>
              </Alert>
            ) : null}
            {visibleEvents.map((event) => (
              <Card key={event.eventId}>
                <CardContent className="space-y-2 pt-4">
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <Badge variant="secondary">{event.type}</Badge>
                    <time className="text-xs text-muted-foreground">
                      {formatDateTime(event.occurredAt)}
                    </time>
                  </div>
                  <p className="text-sm">{event.message}</p>
                  {event.executionId ? (
                    <Button
                      size="sm"
                      variant="ghost"
                      onClick={() => setExecutionId(event.executionId ?? "")}
                    >
                      {event.executionId}
                    </Button>
                  ) : null}
                  {event.payload ? (
                    <details>
                      <summary className="cursor-pointer text-sm">
                        Event data
                      </summary>
                      <JSONValue value={event.payload} />
                    </details>
                  ) : null}
                </CardContent>
              </Card>
            ))}
            {!visibleEvents.length ? (
              <p>
                {events.isLoading
                  ? "Loading events…"
                  : "No matching events on this page."}
              </p>
            ) : null}
            <div className="flex items-center gap-3">
              <Button
                size="sm"
                variant="outline"
                disabled={page === 1}
                onClick={() => setPage((value) => value - 1)}
              >
                Previous
              </Button>
              <span className="text-sm">
                Page {page} · {events.data?.total ?? 0} events
              </span>
              <Button
                size="sm"
                variant="outline"
                disabled={
                  !events.data ||
                  page * events.data.pageSize >= events.data.total
                }
                onClick={() => setPage((value) => value + 1)}
              >
                Next
              </Button>
            </div>
          </TabsContent>
        </Tabs>
      </CardContent>
    </Card>
  );
}

function JSONValue({ label, value }: { label?: string; value: unknown }) {
  return (
    <div>
      {label ? <h4 className="mb-1 text-sm font-medium">{label}</h4> : null}
      <pre className="max-h-80 overflow-auto rounded-md bg-muted p-3 text-xs">
        {JSON.stringify(value, null, 2)}
      </pre>
    </div>
  );
}
