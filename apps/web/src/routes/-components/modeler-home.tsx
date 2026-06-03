import type { RefObject } from "react";

import {
  AlertTriangle,
  ArrowRight,
  Clock3,
  FileCode2,
  FolderOpen,
  GitBranch,
} from "lucide-react";

import { ThemeToggle } from "@/components/theme-toggle";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import {
  Card,
  CardAction,
  CardContent,
  CardDescription,
  CardHeader,
  CardTitle,
} from "@/components/ui/card";
import { Input } from "@/components/ui/input";

export function ModelerHome(props: {
  activeWorkflowPath?: string;
  recent: {
    path: string;
    name: string;
    directory: string;
    openedAt: string;
    exists: boolean;
  }[];
  loading: boolean;
  opening: boolean;
  manualPath: string;
  error: string;
  fileInputRef: RefObject<HTMLInputElement | null>;
  onManualPathChange: (path: string) => void;
  onOpenBrowserFile: () => void;
  onBrowserFileSelected: (file: File) => void;
  onOpenPath: (path: string) => void;
}) {
  return (
    <main className="min-h-[100dvh] bg-background text-foreground">
      <div className="mx-auto flex min-h-[100dvh] w-full max-w-5xl flex-col gap-5 px-3 py-4 sm:gap-6 sm:px-5 sm:py-6">
        <header className="flex flex-col gap-3 border-b border-border pb-4 sm:flex-row sm:flex-wrap sm:items-center sm:justify-between sm:pb-5">
          <div className="flex min-w-0 items-center gap-3">
            <div className="flex size-10 shrink-0 items-center justify-center rounded-md border border-border bg-card">
              <GitBranch />
            </div>
            <div className="min-w-0">
              <h1 className="text-xl font-semibold tracking-tight">
                OrqFlow Modeler
              </h1>
              <div className="truncate text-sm text-muted-foreground">
                Open a workflow source to edit its graph layout and contract
                structure.
              </div>
            </div>
          </div>
          <div className="flex items-center gap-2">
            <Button
              type="button"
              className="flex-1 sm:flex-none"
              onClick={props.onOpenBrowserFile}
              disabled={props.opening}
            >
              <FolderOpen data-icon="inline-start" />
              {props.opening ? "Opening..." : "Open"}
            </Button>
            <input
              ref={props.fileInputRef}
              type="file"
              accept=".orq"
              className="hidden"
              onChange={(event) => {
                const file = event.target.files?.[0];
                event.target.value = "";
                if (file) {
                  props.onBrowserFileSelected(file);
                }
              }}
            />
            <ThemeToggle />
          </div>
        </header>

        {props.error ? (
          <Alert variant="destructive">
            <AlertTriangle className="mr-2 inline h-4 w-4" />
            <AlertTitle>Workflow was not opened</AlertTitle>
            <AlertDescription>{props.error}</AlertDescription>
          </Alert>
        ) : null}

        <section className="grid gap-3">
          <div className="flex flex-col gap-2 sm:flex-row sm:items-center sm:justify-between sm:gap-3">
            <h2 className="text-sm font-semibold tracking-[0.18em] text-muted-foreground uppercase">
              Recent workflows
            </h2>
            {props.activeWorkflowPath ? (
              <Badge variant="secondary">Active workflow ready</Badge>
            ) : null}
          </div>

          {props.loading ? (
            <Card>
              <CardContent className="text-sm text-muted-foreground">
                Loading recent workflows...
              </CardContent>
            </Card>
          ) : props.recent.length > 0 ? (
            <div className="grid gap-2">
              {props.recent.map((workflow) => (
                <Card key={workflow.path} className="gap-3 py-3">
                  <CardHeader className="min-w-0 gap-3 px-3 sm:flex sm:flex-row sm:items-center sm:justify-between">
                    <div className="flex min-w-0 items-center gap-3">
                      <div className="flex size-9 shrink-0 items-center justify-center rounded-md border border-border bg-background">
                        <FileCode2 />
                      </div>
                      <div className="min-w-0">
                        <CardTitle className="truncate text-sm">
                          {workflow.name}
                        </CardTitle>
                        <CardDescription className="truncate text-xs">
                          {workflow.directory}
                        </CardDescription>
                        <div className="mt-1 flex items-center gap-2 text-[11px] text-muted-foreground">
                          <Clock3 />
                          {formatRecentTime(workflow.openedAt)}
                          {!workflow.exists ? (
                            <Badge variant="outline">missing</Badge>
                          ) : null}
                        </div>
                      </div>
                    </div>
                    <CardAction className="self-auto justify-self-auto">
                      <Button
                        type="button"
                        size="sm"
                        variant="secondary"
                        className="w-full sm:w-auto"
                        disabled={!workflow.exists || props.opening}
                        onClick={() => props.onOpenPath(workflow.path)}
                      >
                        <ArrowRight data-icon="inline-start" />
                        Open
                      </Button>
                    </CardAction>
                  </CardHeader>
                </Card>
              ))}
            </div>
          ) : (
            <Card>
              <CardContent className="text-sm text-muted-foreground">
                No workflows opened yet.
              </CardContent>
            </Card>
          )}
        </section>

        <section className="grid gap-3 border-t border-border pt-5">
          <h2 className="text-sm font-semibold tracking-[0.18em] text-muted-foreground uppercase">
            Open by path
          </h2>
          <div className="flex flex-col gap-2 sm:flex-row">
            <Input
              value={props.manualPath}
              placeholder="/path/to/workflow.orq"
              onChange={(event) => props.onManualPathChange(event.target.value)}
              onKeyDown={(event) => {
                if (event.key === "Enter") {
                  props.onOpenPath(props.manualPath);
                }
              }}
            />
            <Button
              type="button"
              variant="secondary"
              className="w-full sm:w-auto"
              disabled={props.opening || !props.manualPath.trim()}
              onClick={() => props.onOpenPath(props.manualPath)}
            >
              <FileCode2 data-icon="inline-start" />
              Open path
            </Button>
          </div>
        </section>
      </div>
    </main>
  );
}

function formatRecentTime(value: string) {
  const date = new Date(value);
  if (Number.isNaN(date.getTime())) {
    return value;
  }
  return new Intl.DateTimeFormat("en-GB", {
    month: "short",
    day: "numeric",
    hour: "2-digit",
    minute: "2-digit",
    hour12: false,
  }).format(date);
}
