import { KeyRound } from "lucide-react";
import { useState } from "react";

import { ThemeToggle } from "@/components/theme-toggle";
import { Badge } from "@/components/ui/badge";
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
import { Separator } from "@/components/ui/separator";
import { SidebarTrigger } from "@/components/ui/sidebar";
import {
  clearControlToken,
  getControlToken,
  setControlToken,
} from "@/lib/api/client";

import type { RuntimeSummary } from "./types";

import { shortCommitHash } from "./operator-state";

export function RuntimeHeader(props: {
  runtime?: RuntimeSummary;
  activeCommitHash: string;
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
    <header className="flex h-(--header-height) shrink-0 items-center gap-2 border-b bg-background px-4">
      <SidebarTrigger className="-ml-1" />
      <Separator
        orientation="vertical"
        className="mx-2 data-[orientation=vertical]:h-4"
      />
      <div className="min-w-0">
        <h1 className="truncate text-base font-medium">Operator Console</h1>
      </div>
      <div className="ml-auto flex items-center gap-2">
        <Badge
          variant={
            props.runtime?.workflowStatus.healthy ? "secondary" : "outline"
          }
        >
          {props.runtime?.workflowStatus.healthy
            ? "Healthy"
            : "Needs attention"}
        </Badge>
        <Badge variant="outline" className="hidden font-mono md:inline-flex">
          {shortCommitHash(props.activeCommitHash)}
        </Badge>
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
