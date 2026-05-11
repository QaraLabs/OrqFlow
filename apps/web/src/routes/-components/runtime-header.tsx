import { ThemeToggle } from "@/components/theme-toggle";
import { Badge } from "@/components/ui/badge";
import { Separator } from "@/components/ui/separator";
import { SidebarTrigger } from "@/components/ui/sidebar";

import type { RuntimeSummary } from "./types";

import { shortCommitHash } from "./operator-state";

export function RuntimeHeader(props: {
  runtime?: RuntimeSummary;
  activeCommitHash: string;
}) {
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
        <ThemeToggle />
      </div>
    </header>
  );
}
