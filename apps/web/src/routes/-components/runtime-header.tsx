import { Link } from "@tanstack/react-router";
import { BriefcaseBusiness, KeyRound, Play, Workflow } from "lucide-react";
import { useState } from "react";

import { ThemeToggle } from "@/components/theme-toggle";
import { Button } from "@/components/ui/button";
import {
  Dialog,
  DialogContent,
  DialogDescription,
  DialogFooter,
  DialogHeader,
  DialogTitle,
  DialogTrigger,
} from "@/components/ui/dialog";
import {
  Field,
  FieldDescription,
  FieldGroup,
  FieldLabel,
} from "@/components/ui/field";
import { Input } from "@/components/ui/input";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  clearControlToken,
  getControlToken,
  setControlToken,
} from "@/lib/api/client";

import type { WorkflowOption } from "./operator-state";

export function RuntimeHeader(props: {
  selectedWorkflowId: string;
  workflowOptions: WorkflowOption[];
  onChangeWorkflowId: (workflowId: string) => void;
}) {
  const [isTokenDialogOpen, setIsTokenDialogOpen] = useState(false);
  const [token, setToken] = useState(getControlToken);
  const hasToken = token.trim().length > 0;
  function saveToken() {
    setControlToken(token);
    setToken(getControlToken());
    setIsTokenDialogOpen(false);
  }

  function removeToken() {
    clearControlToken();
    setToken("");
    setIsTokenDialogOpen(false);
  }

  return (
    <header className="flex min-h-14 shrink-0 flex-wrap items-center gap-3 border-b bg-background px-3 py-2 lg:px-4">
      <Link
        to="/"
        className="flex min-w-0 items-center gap-2 rounded-md px-1 py-1 text-foreground outline-none hover:text-primary focus-visible:ring-2 focus-visible:ring-ring"
      >
        <Workflow className="h-5 w-5 shrink-0 text-primary" />
        <span className="truncate text-sm font-semibold">OrqFlow</span>
      </Link>

      <div className="flex min-w-[15rem] flex-1 items-center gap-2 md:max-w-md">
        <Select
          value={props.selectedWorkflowId || undefined}
          onValueChange={props.onChangeWorkflowId}
        >
          <SelectTrigger
            aria-label="Select workflow"
            className="h-9 min-w-0 bg-background"
          >
            <SelectValue placeholder="Select workflow" />
          </SelectTrigger>
          <SelectContent>
            {props.workflowOptions.map((workflow) => (
              <SelectItem key={workflow.workflowId} value={workflow.workflowId}>
                {workflow.label}
              </SelectItem>
            ))}
          </SelectContent>
        </Select>
      </div>

      <div className="ml-auto flex items-center gap-2">
        {props.selectedWorkflowId ? (
          <Button asChild type="button" size="sm">
            <Link
              to="/swagger"
              search={{ workflowId: props.selectedWorkflowId }}
              target="_blank"
              rel="noreferrer"
            >
              <Play />
              Start Request
            </Link>
          </Button>
        ) : (
          <Button type="button" size="sm" disabled>
            <Play />
            Start Request
          </Button>
        )}
        <Button asChild type="button" variant="secondary" size="sm">
          <Link to="/jobs">
            <BriefcaseBusiness />
            Jobs
          </Link>
        </Button>
        <Dialog open={isTokenDialogOpen} onOpenChange={setIsTokenDialogOpen}>
          <DialogTrigger asChild>
            <Button
              type="button"
              variant={hasToken ? "secondary" : "ghost"}
              size="icon-sm"
              aria-label="Configure control token"
            >
              <KeyRound data-icon="inline-start" />
            </Button>
          </DialogTrigger>
          <DialogContent>
            <DialogHeader>
              <DialogTitle>Control Token</DialogTitle>
              <DialogDescription>
                Store the bearer token used by protected operator API calls in
                this browser.
              </DialogDescription>
            </DialogHeader>
            <FieldGroup>
              <Field>
                <FieldLabel htmlFor="control-token">Bearer token</FieldLabel>
                <Input
                  id="control-token"
                  type="password"
                  autoComplete="off"
                  value={token}
                  onChange={(event) => setToken(event.target.value)}
                />
                <FieldDescription>
                  Leave empty to use the console without a configured token.
                </FieldDescription>
              </Field>
            </FieldGroup>
            <DialogFooter>
              <Button
                type="button"
                variant="outline"
                onClick={removeToken}
                disabled={!hasToken}
              >
                Clear
              </Button>
              <Button type="button" onClick={saveToken}>
                Save
              </Button>
            </DialogFooter>
          </DialogContent>
        </Dialog>
        <ThemeToggle />
      </div>
    </header>
  );
}
