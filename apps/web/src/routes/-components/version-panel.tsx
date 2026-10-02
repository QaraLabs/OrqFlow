import { useState } from "react";

import type { GraphDiff } from "@/lib/api/operations";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Badge } from "@/components/ui/badge";
import { Button } from "@/components/ui/button";
import { Card, CardContent, CardHeader, CardTitle } from "@/components/ui/card";
import { Field, FieldDescription, FieldLabel } from "@/components/ui/field";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";
import {
  useMigration,
  useMigrationPreview,
  useVersionComparison,
  useWorkflowVersions,
} from "@/lib/api/operations";

import type { Request, WorkflowSnapshot } from "./types";

import { parseMapping } from "./operations-state";
import { OperatorDialog } from "./operator-dialog";
import { isTerminalRequest } from "./operator-state";

export function VersionComparison({
  workflowId,
  snapshots,
  currentId,
}: {
  workflowId: string;
  snapshots: WorkflowSnapshot[];
  currentId: string;
}) {
  const [open, setOpen] = useState(false);
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");
  const source =
    from ||
    snapshots.find((snapshot) => snapshot.snapshotId !== currentId)
      ?.snapshotId ||
    currentId;
  const target = to || currentId;
  const diff = useVersionComparison(open ? workflowId : "", source, target);
  return (
    <>
      <Button size="sm" variant="outline" onClick={() => setOpen(true)}>
        Compare versions
      </Button>
      <OperatorDialog
        title="Compare workflow versions"
        open={open}
        onClose={() => setOpen(false)}
        wide
      >
        <div className="grid gap-3 md:grid-cols-2">
          <VersionSelect
            label="From version"
            value={source}
            snapshots={snapshots}
            onChange={setFrom}
          />
          <VersionSelect
            label="To version"
            value={target}
            snapshots={snapshots}
            onChange={setTo}
          />
        </div>
        <p className="text-sm text-muted-foreground">
          Published versions are immutable. Existing requests keep their pinned
          version until an explicit migration.
        </p>
        {diff.error ? <ActionError error={diff.error} /> : null}
        {diff.isLoading ? <p>Comparing versions…</p> : null}
        {diff.data ? <DiffView diff={diff.data} /> : null}
      </OperatorDialog>
    </>
  );
}

export function RequestMigration({ request }: { request: Request }) {
  const versions = useWorkflowVersions(request.workflowId);
  const [target, setTarget] = useState("");
  const [mapping, setMapping] = useState("{}");
  const [inputError, setInputError] = useState("");
  const [previewSource, setPreviewSource] = useState("");
  const preview = useMigrationPreview(request.requestId);
  const migrate = useMigration(request.requestId);
  const candidates = (versions.data ?? []).filter(
    (snapshot) => snapshot.snapshotId !== request.workflowSnapshotId,
  );
  const targetId = target || candidates[0]?.snapshotId || "";
  const canApply = Boolean(
    preview.data?.canMigrate &&
    preview.data.expectedRevision === request.revision &&
    preview.data.targetSnapshotId === targetId &&
    previewSource === mapping &&
    !migrate.isPending &&
    !preview.isPending,
  );
  async function inspect() {
    setInputError("");
    try {
      const parsed = parseMapping(mapping);
      await preview.mutateAsync({
        targetSnapshotId: targetId,
        mapping: parsed,
        expectedRevision: request.revision,
      });
      setPreviewSource(mapping);
    } catch (error) {
      setInputError(
        error instanceof Error ? error.message : "Could not preview migration.",
      );
    }
  }
  if (isTerminalRequest(request)) return null;
  return (
    <Card>
      <CardHeader>
        <CardTitle>Migrate this request</CardTitle>
      </CardHeader>
      <CardContent className="space-y-3">
        <p className="text-sm text-muted-foreground">
          Preview compatibility before changing the pinned version. Existing
          waits and variable scopes are preserved. Unmapped node IDs retain
          their identity.
        </p>
        <VersionSelect
          label="Target version"
          value={targetId}
          snapshots={candidates}
          onChange={setTarget}
        />
        <Field>
          <FieldLabel htmlFor="migration-mapping">Node mappings</FieldLabel>
          <Textarea
            id="migration-mapping"
            value={mapping}
            onChange={(event) => setMapping(event.target.value)}
            aria-invalid={Boolean(inputError)}
            className="font-mono"
          />
          <FieldDescription>
            JSON object: source node ID → target node ID. Use an empty object
            when IDs are unchanged.
          </FieldDescription>
        </Field>
        {versions.error ? <ActionError error={versions.error} /> : null}
        {inputError ? <ActionError error={new Error(inputError)} /> : null}
        {migrate.error ? <ActionError error={migrate.error} /> : null}
        <div className="flex flex-wrap gap-2">
          <Button
            variant="outline"
            disabled={!targetId || preview.isPending}
            onClick={() => void inspect()}
          >
            Preview migration
          </Button>
          <Button
            disabled={!canApply}
            onClick={() => {
              if (preview.variables) migrate.mutate(preview.variables);
            }}
          >
            Apply verified migration
          </Button>
        </div>
        {preview.data ? (
          <>
            <Badge variant={canApply ? "default" : "secondary"}>
              {canApply
                ? "Compatible with current request revision"
                : "Preview must pass for the current revision"}
            </Badge>
            {preview.data.issues.map((issue, index) => (
              <Alert
                key={`${issue.path}:${issue.code}:${index}`}
                variant="destructive"
              >
                <AlertDescription>
                  {issue.path}: {issue.message}
                </AlertDescription>
              </Alert>
            ))}
            <DiffView diff={preview.data.diff} />
          </>
        ) : null}
        {migrate.isSuccess ? (
          <p role="status">Request migrated successfully.</p>
        ) : null}
      </CardContent>
    </Card>
  );
}

function VersionSelect({
  label,
  value,
  snapshots,
  onChange,
}: {
  label: string;
  value: string;
  snapshots: WorkflowSnapshot[];
  onChange: (value: string) => void;
}) {
  return (
    <Field>
      <FieldLabel>{label}</FieldLabel>
      <Select value={value} onValueChange={onChange}>
        <SelectTrigger aria-label={label}>
          <SelectValue placeholder="Select a version" />
        </SelectTrigger>
        <SelectContent>
          {snapshots.map((snapshot) => (
            <SelectItem key={snapshot.snapshotId} value={snapshot.snapshotId}>
              Revision {snapshot.revision} · {snapshot.snapshotId.slice(0, 12)}
            </SelectItem>
          ))}
        </SelectContent>
      </Select>
    </Field>
  );
}

export function DiffView({ diff }: { diff: GraphDiff }) {
  return (
    <div className="space-y-3">
      <div className="flex gap-2">
        <Badge variant={diff.executableChanged ? "default" : "secondary"}>
          {diff.executableChanged
            ? "Execution changes"
            : "No executable changes"}
        </Badge>
        {diff.presentationChanged ? (
          <Badge variant="outline">Presentation changes</Badge>
        ) : null}
      </div>
      {!diff.changes.length ? <p className="text-sm">No changes.</p> : null}
      {diff.changes.map((change) => (
        <details
          key={`${change.path}:${change.kind}`}
          className="rounded-md border p-3"
        >
          <summary className="cursor-pointer text-sm">
            <Badge variant="outline">{change.kind}</Badge> {change.path}
          </summary>
          <div className="mt-2 grid gap-2 md:grid-cols-2">
            <pre className="overflow-auto bg-muted p-2 text-xs">
              {JSON.stringify(change.before ?? null, null, 2)}
            </pre>
            <pre className="overflow-auto bg-muted p-2 text-xs">
              {JSON.stringify(change.after ?? null, null, 2)}
            </pre>
          </div>
        </details>
      ))}
    </div>
  );
}

function ActionError({ error }: { error: Error }) {
  return (
    <Alert variant="destructive">
      <AlertDescription>{error.message}</AlertDescription>
    </Alert>
  );
}
