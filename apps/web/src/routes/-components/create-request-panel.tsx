import { CheckCircle2, Plus, Shuffle } from "lucide-react";

import { Alert, AlertDescription, AlertTitle } from "@/components/ui/alert";
import { Button } from "@/components/ui/button";
import { Field, FieldLabel } from "@/components/ui/field";
import { Textarea } from "@/components/ui/textarea";

import type { PayloadValidation } from "./create-request-payload";

import { Stack, TechnicalDetails } from "./operator-components";

export function CreateRequestPanel(props: {
  body: string;
  error: string;
  validation: PayloadValidation;
  isPending: boolean;
  schema?: Record<string, unknown>;
  randomExample: string;
  onChangeBody: (body: string) => void;
  onUseRandom: () => void;
  onSubmit: () => void;
}) {
  const validationIssues = props.validation.issues.slice(0, 4);

  return (
    <Stack>
      <div className="grid min-w-0 items-start gap-4 xl:grid-cols-[minmax(0,1fr)_minmax(16rem,0.65fr)]">
        <div className="flex min-w-0 flex-col gap-3">
          <div className="rounded-lg border bg-muted/20 p-3">
            <div className="flex flex-wrap items-center justify-between gap-3">
              <div className="min-w-0">
                <div className="text-sm font-medium">New request payload</div>
              </div>
              <Button
                type="button"
                variant="outline"
                size="sm"
                disabled={props.isPending}
                onClick={props.onUseRandom}
              >
                <Shuffle className="h-4 w-4" />
                Random
              </Button>
            </div>
          </div>
          <Field>
            <FieldLabel htmlFor="new-request-payload">Payload</FieldLabel>
            <Textarea
              id="new-request-payload"
              aria-invalid={!props.validation.valid}
              className="min-h-[22rem] w-full min-w-0 resize-y overflow-auto font-mono text-xs leading-5 break-all whitespace-pre-wrap"
              wrap="soft"
              spellCheck={false}
              value={props.body}
              onChange={(event) => props.onChangeBody(event.target.value)}
            />
          </Field>
          {props.error ? (
            <Alert variant="destructive">
              <AlertTitle>Invalid payload</AlertTitle>
              <AlertDescription>{props.error}</AlertDescription>
            </Alert>
          ) : null}
          {!props.error && props.validation.valid ? (
            <Alert>
              <CheckCircle2 />
              <AlertTitle>Payload is valid</AlertTitle>
              <AlertDescription>
                Payload matches the entry schema.
              </AlertDescription>
            </Alert>
          ) : null}
          {!props.error && !props.validation.valid ? (
            <Alert variant="destructive">
              <AlertTitle>Payload validation</AlertTitle>
              <AlertDescription>
                <ul className="list-inside list-disc">
                  {validationIssues.map((issue) => (
                    <li key={issue}>{issue}</li>
                  ))}
                </ul>
              </AlertDescription>
            </Alert>
          ) : null}
          <div className="flex flex-wrap justify-end gap-2 overflow-hidden">
            <Button
              type="button"
              disabled={props.isPending || !props.validation.valid}
              onClick={props.onSubmit}
            >
              <Plus className="mr-2 h-4 w-4" />
              Create
            </Button>
          </div>
        </div>
        <TechnicalDetails title="Expected JSON">
          <SchemaSummary schema={props.schema} />
          <pre className="max-h-72 overflow-auto rounded-lg bg-background p-3 text-xs text-muted-foreground">
            {props.randomExample}
          </pre>
        </TechnicalDetails>
      </div>
    </Stack>
  );
}

function SchemaSummary(props: { schema?: Record<string, unknown> }) {
  const fields = schemaFields(props.schema);
  if (fields.length === 0) {
    return null;
  }
  return (
    <div className="rounded-md border bg-background p-3 text-xs">
      <div className="font-medium text-foreground">Required fields</div>
      <div className="mt-2 grid gap-2">
        {fields.map((field) => (
          <div
            key={field.path}
            className="flex min-w-0 items-center justify-between gap-3"
          >
            <span className="truncate font-mono text-foreground">
              {field.path}
            </span>
            <span className="shrink-0 rounded-sm bg-muted px-1.5 py-0.5 font-mono text-muted-foreground">
              {field.type}
            </span>
          </div>
        ))}
      </div>
    </div>
  );
}

function schemaFields(schema: unknown, prefix = "") {
  if (!isSchemaObject(schema)) {
    return [];
  }

  const properties = isSchemaObject(schema.properties) ? schema.properties : {};
  const required = Array.isArray(schema.required)
    ? schema.required.filter(
        (field): field is string => typeof field === "string",
      )
    : Object.keys(properties);
  const fields: Array<{ path: string; type: string }> = [];

  for (const field of required) {
    const childSchema = properties[field];
    const path = prefix ? `${prefix}.${field}` : field;
    const type = schemaType(childSchema);
    fields.push({ path, type });
    if (type === "object") {
      fields.push(...schemaFields(childSchema, path));
    }
    if (type === "array" && isSchemaObject(childSchema)) {
      fields.push(...schemaFields(childSchema.items, `${path}[]`));
    }
  }

  return fields;
}

function schemaType(schema: unknown) {
  if (!isSchemaObject(schema)) {
    return "any";
  }
  if (schema.format === "uuid") {
    return "uuid";
  }
  return typeof schema.type === "string" ? schema.type : "any";
}

function isSchemaObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}
