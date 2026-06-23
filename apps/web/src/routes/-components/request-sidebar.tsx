import { Link } from "@tanstack/react-router";
import { Activity, ClipboardList, History, Plus } from "lucide-react";

import { Button } from "@/components/ui/button";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import {
  Sidebar,
  SidebarContent,
  SidebarFooter,
  SidebarGroup,
  SidebarGroupContent,
  SidebarGroupLabel,
  SidebarHeader,
  SidebarMenu,
  SidebarMenuBadge,
  SidebarMenuButton,
  SidebarMenuItem,
} from "@/components/ui/sidebar";

import type { RequestCounts } from "./operator-state";
import type { RuntimeSummary } from "./types";

import {
  WORKFLOW_COMMIT_ALL_FILTER,
  formatWorkflowCommitOption,
} from "./operator-state";

export type OperatorView = "instances" | "runtime";

export function RequestSidebar(props: {
  runtime?: RuntimeSummary;
  counts: RequestCounts;
  activeCommitHash: string;
  commitOptions: string[];
  canCreateRequest: boolean;
  activeView: OperatorView;
  onChangeWorkflowCommitHash: (commitHash: string) => void;
  onOpenCreateRequest: () => void;
}) {
  return (
    <Sidebar collapsible="offcanvas" variant="inset">
      <SidebarHeader>
        <SidebarMenu>
          <SidebarMenuItem>
            <SidebarMenuButton size="lg" isActive>
              <Activity className="text-primary" />
              <div className="min-w-0">
                <div className="truncate font-semibold">OrqFlow</div>
                <div className="truncate text-xs text-sidebar-foreground/70">
                  {props.runtime?.workflowDefinition.name ??
                    "No active workflow"}
                </div>
              </div>
            </SidebarMenuButton>
          </SidebarMenuItem>
        </SidebarMenu>
      </SidebarHeader>

      <SidebarContent>
        <SidebarGroup>
          <SidebarGroupLabel>Workflow Version</SidebarGroupLabel>
          <SidebarGroupContent>
            <Select
              value={props.activeCommitHash}
              onValueChange={props.onChangeWorkflowCommitHash}
            >
              <SelectTrigger
                aria-label="Filter by workflow commit"
                className="h-8 w-full font-mono"
              >
                <SelectValue placeholder="All commits" />
              </SelectTrigger>
              <SelectContent>
                <SelectItem value={WORKFLOW_COMMIT_ALL_FILTER}>
                  {formatWorkflowCommitOption(WORKFLOW_COMMIT_ALL_FILTER)}
                </SelectItem>
                {props.commitOptions.map((commitHash) => (
                  <SelectItem key={commitHash} value={commitHash}>
                    {formatWorkflowCommitOption(commitHash)}
                  </SelectItem>
                ))}
              </SelectContent>
            </Select>
          </SidebarGroupContent>
        </SidebarGroup>

        <SidebarGroup>
          <SidebarGroupLabel>Operations</SidebarGroupLabel>
          <SidebarMenu>
            <SidebarMenuItem>
              <SidebarMenuButton
                asChild
                isActive={props.activeView === "instances"}
              >
                <Link to="/">
                  <ClipboardList />
                  <span>Instances</span>
                </Link>
              </SidebarMenuButton>
              <SidebarMenuBadge>{props.counts.active}</SidebarMenuBadge>
            </SidebarMenuItem>
            <SidebarMenuItem>
              <SidebarMenuButton
                asChild
                isActive={props.activeView === "runtime"}
              >
                <Link to="/runtime">
                  <History />
                  <span>Runtime</span>
                </Link>
              </SidebarMenuButton>
            </SidebarMenuItem>
          </SidebarMenu>
        </SidebarGroup>
      </SidebarContent>

      <SidebarFooter>
        <Button
          size="sm"
          className="w-full"
          disabled={!props.canCreateRequest}
          onClick={props.onOpenCreateRequest}
        >
          <Plus />
          New Request
        </Button>
      </SidebarFooter>
    </Sidebar>
  );
}
