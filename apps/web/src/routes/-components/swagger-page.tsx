import { BookOpen } from "lucide-react";
import { lazy, Suspense, useMemo } from "react";

import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Card, CardContent, CardHeader } from "@/components/ui/card";
import { useWorkflowsQuery } from "@/lib/api/operator";

import { buildWorkflowOptions } from "./operator-state";
import { RuntimeHeader } from "./runtime-header";

const SwaggerUI = lazy(async () => {
  await import("swagger-ui-react/swagger-ui.css");
  const module = await import("swagger-ui-react");
  return { default: module.default };
});

export function SwaggerPage(props: {
  workflowId?: string;
  onWorkflowChange: (workflowId: string) => void;
}) {
  const workflows = useWorkflowsQuery();
  const workflowOptions = useMemo(
    () => buildWorkflowOptions(workflows.data ?? []),
    [workflows.data],
  );
  const selectedWorkflowId = workflowOptions.some(
    (item) => item.workflowId === props.workflowId,
  )
    ? (props.workflowId ?? "")
    : (workflowOptions.at(0)?.workflowId ?? "");
  const specURL = selectedWorkflowId
    ? `/api/v1/openapi.json?workflowId=${encodeURIComponent(selectedWorkflowId)}`
    : "";

  return (
    <div className="flex h-svh min-h-0 flex-col overflow-hidden bg-muted/20">
      <RuntimeHeader
        selectedWorkflowId={selectedWorkflowId}
        workflowOptions={workflowOptions}
        onChangeWorkflowId={props.onWorkflowChange}
      />
      <main className="min-h-0 flex-1 overflow-auto p-4 lg:p-6">
        <div className="mx-auto flex max-w-screen-2xl flex-col gap-4">
          <div>
            <h1 className="flex items-center gap-2 text-xl font-semibold">
              <BookOpen className="size-5" />
              API Reference
            </h1>
            <p className="text-sm text-muted-foreground">
              Call every HTTP entrypoint exposed by the selected workflow.
            </p>
          </div>

          {workflows.isPending ? (
            <Card>
              <CardHeader className="text-sm text-muted-foreground">
                Loading workflows...
              </CardHeader>
            </Card>
          ) : workflows.isError ? (
            <Alert variant="destructive">
              <AlertTitle>Unable to load workflows</AlertTitle>
              <AlertDescription>{workflows.error.message}</AlertDescription>
            </Alert>
          ) : specURL ? (
            <Card>
              <CardContent className="p-0">
                <Suspense
                  fallback={<div className="p-4">Loading API reference...</div>}
                >
                  <SwaggerUI key={specURL} url={specURL} tryItOutEnabled />
                </Suspense>
              </CardContent>
            </Card>
          ) : (
            <Alert>
              <AlertTitle>No workflow available</AlertTitle>
              <AlertDescription>
                Deploy a workflow before opening its API reference.
              </AlertDescription>
            </Alert>
          )}
        </div>
      </main>
    </div>
  );
}
