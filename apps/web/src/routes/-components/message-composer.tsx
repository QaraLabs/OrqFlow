import { useState } from "react";

import { Alert, AlertDescription } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Field, FieldDescription, FieldLabel } from "@/components/ui/field";
import {
  Select,
  SelectContent,
  SelectItem,
  SelectTrigger,
  SelectValue,
} from "@/components/ui/select";
import { Textarea } from "@/components/ui/textarea";

import type { Execution } from "./types";

import { InfoCard } from "./operator-components";

export function parseMessagePayload(source: string): Record<string, unknown> {
  let value: unknown;
  try {
    value = JSON.parse(source);
  } catch {
    throw new Error("Enter valid JSON for the message.");
  }
  if (!value || typeof value !== "object" || Array.isArray(value))
    throw new Error("Message payload must be a JSON object.");
  return value as Record<string, unknown>;
}

export function MessageComposer(props: {
  executions: Execution[];
  isPending: boolean;
  onSend: (
    executionId: string,
    topic: string,
    payload: Record<string, unknown>,
  ) => Promise<unknown>;
}) {
  const waiting = props.executions.filter(
    (execution) =>
      execution.status === "waiting" &&
      execution.waitingTopic &&
      !execution.taskId &&
      !execution.taskTopic &&
      !execution.scopeInterruptId,
  );
  const [selectedId, setSelectedId] = useState("");
  const [source, setSource] = useState("{}");
  const [inputError, setInputError] = useState("");
  const [sendError, setSendError] = useState("");
  const selected =
    waiting.find((execution) => execution.executionId === selectedId) ??
    waiting.at(0);
  if (!selected) return null;

  async function send() {
    if (!selected?.waitingTopic) return;
    setInputError("");
    setSendError("");
    let payload: Record<string, unknown>;
    try {
      payload = parseMessagePayload(source);
    } catch (error) {
      setInputError((error as Error).message);
      return;
    }
    try {
      await props.onSend(selected.executionId, selected.waitingTopic, payload);
      setSource("{}");
    } catch (error) {
      setSendError(
        error instanceof Error
          ? error.message
          : "Could not deliver the message.",
      );
    }
  }

  return (
    <InfoCard title="Waiting for message">
      <div className="space-y-4">
        <Field>
          <FieldLabel htmlFor="message-wait">Waiting execution</FieldLabel>
          <Select value={selected.executionId} onValueChange={setSelectedId}>
            <SelectTrigger id="message-wait">
              <SelectValue />
            </SelectTrigger>
            <SelectContent>
              {waiting.map((execution) => (
                <SelectItem
                  key={execution.executionId}
                  value={execution.executionId}
                >
                  {execution.blockId} · {execution.waitingTopic} ·{" "}
                  {execution.executionId.slice(0, 8)}
                </SelectItem>
              ))}
            </SelectContent>
          </Select>
        </Field>
        <Field>
          <FieldLabel htmlFor="message-payload">
            Message payload (JSON)
          </FieldLabel>
          <Textarea
            id="message-payload"
            value={source}
            onChange={(event) => setSource(event.target.value)}
            aria-invalid={!!inputError}
            rows={5}
          />
          {inputError ? (
            <FieldDescription role="alert">{inputError}</FieldDescription>
          ) : null}
        </Field>
        {sendError ? (
          <Alert variant="destructive">
            <AlertDescription>{sendError}</AlertDescription>
          </Alert>
        ) : null}
        <Button onClick={() => void send()} disabled={props.isPending}>
          Send message
        </Button>
      </div>
    </InfoCard>
  );
}
