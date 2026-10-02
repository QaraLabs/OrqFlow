import { useState } from "react";

import type { HumanTask } from "@/lib/api/operations";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Field, FieldLabel } from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import { Textarea } from "@/components/ui/textarea";
import { useTaskAction, useTasks } from "@/lib/api/operations";

import { OperatorDialog } from "./operator-dialog";
import { formatDateTime } from "./operator-state";
import { parseRequestPayload } from "./runtime-header";

export function TaskWorkspace({
  workflowId,
  onOpenRequest,
}: {
  workflowId: string;
  onOpenRequest: (id: string) => void;
}) {
  const [page, setPage] = useState(1);
  const [selected, setSelected] = useState<HumanTask | null>(null);
  const tasks = useTasks(workflowId, page);
  // Always use the refreshed revision while a task remains in the page.
  const task =
    tasks.data?.items.find((item) => item.taskId === selected?.taskId) ??
    selected;
  return (
    <Card>
      <CardHeader>
        <CardTitle>Human tasks</CardTitle>
        <p className="text-sm text-muted-foreground">
          Complete pending work and inspect the request behind each task.
        </p>
      </CardHeader>
      <CardContent className="space-y-3">
        {tasks.error ? (
          <Alert variant="destructive">
            <AlertDescription>{tasks.error.message}</AlertDescription>
          </Alert>
        ) : null}
        {(tasks.data?.items ?? []).map((item) => (
          <Card key={item.taskId}>
            <CardContent className="flex flex-wrap items-center justify-between gap-3 pt-4">
              <div>
                <p className="font-medium">{item.title || item.topic}</p>
                <p className="text-sm text-muted-foreground">
                  {item.assignee || "Unassigned"}
                  {item.dueAt ? ` · due ${formatDateTime(item.dueAt)}` : ""}
                </p>
                {item.candidateGroups?.map((group) => (
                  <Badge className="mr-1" key={group} variant="outline">
                    {group}
                  </Badge>
                ))}
              </div>
              <div className="flex gap-2">
                <Button
                  variant="outline"
                  size="sm"
                  onClick={() => onOpenRequest(item.requestId)}
                >
                  Inspect request
                </Button>
                <Button size="sm" onClick={() => setSelected(item)}>
                  Open task
                </Button>
              </div>
            </CardContent>
          </Card>
        ))}
        {!tasks.data?.items.length ? (
          <p className="text-sm text-muted-foreground">
            {tasks.isLoading ? "Loading tasks…" : "No pending human tasks."}
          </p>
        ) : null}
        <div className="flex items-center gap-3">
          <Button
            variant="outline"
            size="sm"
            disabled={page === 1}
            onClick={() => setPage((value) => value - 1)}
          >
            Previous
          </Button>
          <span className="text-sm">
            Page {page} · {tasks.data?.total ?? 0} tasks
          </span>
          <Button
            variant="outline"
            size="sm"
            disabled={
              !tasks.data || page * tasks.data.pageSize >= tasks.data.total
            }
            onClick={() => setPage((value) => value + 1)}
          >
            Next
          </Button>
        </div>
        <OperatorDialog
          title={task?.title || "Human task"}
          open={Boolean(task)}
          onClose={() => setSelected(null)}
        >
          {task ? (
            <TaskForm
              key={task.taskId}
              task={task}
              onComplete={() => setSelected(null)}
            />
          ) : null}
        </OperatorDialog>
      </CardContent>
    </Card>
  );
}

function TaskForm({
  task,
  onComplete,
}: {
  task: HumanTask;
  onComplete: () => void;
}) {
  const [output, setOutput] = useState("{}");
  const [assignee, setAssignee] = useState(task.assignee ?? "");
  const [error, setError] = useState("");
  const action = useTaskAction();
  async function complete() {
    setError("");
    try {
      await action.mutateAsync({
        taskId: task.taskId,
        action: "complete",
        expectedRevision: task.revision,
        output: parseRequestPayload(output),
      });
      onComplete();
    } catch (failure) {
      setError(
        failure instanceof Error ? failure.message : "Task completion failed.",
      );
    }
  }
  return (
    <div className="space-y-4">
      <p className="text-sm text-muted-foreground">
        {task.topic} · request {task.requestId}
      </p>
      {task.formKey ? <p className="text-sm">Form: {task.formKey}</p> : null}
      <Field>
        <FieldLabel htmlFor="task-assignee">Assignee</FieldLabel>
        <div className="flex gap-2">
          <Input
            id="task-assignee"
            value={assignee}
            onChange={(event) => setAssignee(event.target.value)}
          />
          <Button
            variant="outline"
            disabled={action.isPending}
            onClick={() =>
              action.mutate({
                taskId: task.taskId,
                action: "claim",
                expectedRevision: task.revision,
                assignee: assignee.trim(),
              })
            }
          >
            {assignee.trim() ? "Assign" : "Unassign"}
          </Button>
        </div>
      </Field>
      <Field>
        <FieldLabel htmlFor="task-output">Completion data</FieldLabel>
        <Textarea
          id="task-output"
          className="min-h-40 font-mono"
          value={output}
          aria-invalid={Boolean(error)}
          onChange={(event) => setOutput(event.target.value)}
        />
      </Field>
      {error || action.error ? (
        <Alert variant="destructive">
          <AlertDescription>{error || action.error?.message}</AlertDescription>
        </Alert>
      ) : null}
      <Button disabled={action.isPending} onClick={() => void complete()}>
        Complete task
      </Button>
    </div>
  );
}
