import { Link } from "@tanstack/react-router";
import {
  BriefcaseBusiness,
  KeyRound,
  PencilRuler,
  Play,
  Workflow,
} from "lucide-react";
import { useRef, useState } from "react";

import { ThemeToggle } from "@/components/theme-toggle";
import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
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
import { useStartWorkflowRequestMutation } from "@/lib/api/operator";

import type { WorkflowOption } from "./operator-state";

export function RuntimeHeader(props: {
  selectedWorkflowId: string;
  workflowOptions: WorkflowOption[];
  onChangeWorkflowId: (workflowId: string) => void;
}) {
  const [isTokenDialogOpen, setIsTokenDialogOpen] = useState(false);
  const [token, setToken] = useState(getControlToken);
  const [isStartDialogOpen, setIsStartDialogOpen] = useState(false);
  const [requestJSON, setRequestJSON] = useState("{}");
  const [businessKey, setBusinessKey] = useState("");
  const [inputError, setInputError] = useState("");
  const startRequestTrigger = useRef<HTMLButtonElement>(null);
  const startRequest = useStartWorkflowRequestMutation();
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

  async function submitRequest() {
    setInputError("");
    let payload: Record<string, unknown>;
    try {
      payload = parseRequestPayload(requestJSON);
    } catch (error) {
      setInputError(
        error instanceof Error ? error.message : "Enter a JSON object.",
      );
      return;
    }
    try {
      await startRequest.mutateAsync({
        workflowId: props.selectedWorkflowId,
        payload,
        businessKey: businessKey.trim() || undefined,
      });
      setIsStartDialogOpen(false);
      setRequestJSON("{}");
      setBusinessKey("");
    } catch (error) {
      setInputError(
        error instanceof Error ? error.message : "Could not start request.",
      );
    }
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
          value={props.selectedWorkflowId}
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

      <div className="flex w-full flex-wrap items-center justify-start gap-2 lg:ml-auto lg:w-auto lg:flex-nowrap">
        {props.selectedWorkflowId ? (
          <>
            <Button
              ref={startRequestTrigger}
              type="button"
              size="sm"
              onClick={() => setIsStartDialogOpen(true)}
            >
              <Play />
              Start Request
            </Button>
            <Button asChild type="button" variant="secondary" size="sm">
              <Link
                to="/swagger"
                search={{ workflowId: props.selectedWorkflowId }}
                target="_blank"
                rel="noreferrer"
              >
                Swagger
              </Link>
            </Button>
          </>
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
        <Button asChild type="button" variant="secondary" size="sm">
          <Link to="/modeler">
            <PencilRuler />
            Modeler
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
      <Dialog open={isStartDialogOpen} onOpenChange={setIsStartDialogOpen}>
        <DialogContent
          className="sm:max-w-xl"
          onCloseAutoFocus={(event) => {
            event.preventDefault();
            startRequestTrigger.current?.focus();
          }}
        >
          <DialogHeader>
            <DialogTitle>Start {props.selectedWorkflowId}</DialogTitle>
            <DialogDescription>
              Create a request using this workflow’s entry data.
            </DialogDescription>
          </DialogHeader>
          <FieldGroup>
            <Field>
              <FieldLabel htmlFor="request-payload">Request JSON</FieldLabel>
              <textarea
                id="request-payload"
                aria-invalid={Boolean(inputError)}
                autoCapitalize="off"
                autoCorrect="off"
                spellCheck={false}
                value={requestJSON}
                onChange={(event) => {
                  setRequestJSON(event.target.value);
                  setInputError("");
                  startRequest.reset();
                }}
                className="min-h-40 w-full resize-y rounded-md border bg-background px-3 py-2 font-mono text-sm outline-none focus-visible:ring-2 focus-visible:ring-ring"
              />
              <FieldDescription>
                Enter a JSON object for the workflow input.
              </FieldDescription>
            </Field>
            <Field>
              <FieldLabel htmlFor="business-key">
                Business key (optional)
              </FieldLabel>
              <Input
                id="business-key"
                value={businessKey}
                onChange={(event) => setBusinessKey(event.target.value)}
                placeholder="e.g. order-1042"
                autoComplete="off"
              />
            </Field>
          </FieldGroup>
          {inputError ? (
            <Alert variant="destructive">
              <AlertTitle>Request not started</AlertTitle>
              <AlertDescription>{inputError}</AlertDescription>
            </Alert>
          ) : null}
          <DialogFooter>
            <Button
              type="button"
              variant="outline"
              onClick={() => setIsStartDialogOpen(false)}
            >
              Cancel
            </Button>
            <Button
              type="button"
              disabled={startRequest.isPending}
              onClick={() => void submitRequest()}
            >
              {startRequest.isPending ? "Starting…" : "Start Request"}
            </Button>
          </DialogFooter>
        </DialogContent>
      </Dialog>
    </header>
  );
}

export function parseRequestPayload(source: string): Record<string, unknown> {
  let value: unknown;
  try {
    value = JSON.parse(source);
  } catch {
    throw new Error("Enter valid JSON before starting the request.");
  }
  if (!value || typeof value !== "object" || Array.isArray(value)) {
    throw new Error("Request input must be a JSON object.");
  }
  return value as Record<string, unknown>;
}
