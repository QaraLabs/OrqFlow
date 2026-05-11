import { formatJSON } from "./operator-state";

type JSONSchema = Record<string, unknown>;

export type PayloadValidation = {
  valid: boolean;
  issues: string[];
};

const CUSTOMER_IDS = [
  "aaaaaaaa-aaaa-aaaa-aaaa-aaaaaaaaaaaa",
  "1f6f70f7-e8d4-4d72-a5a2-2dff0b7f98b2",
  "9f19f16f-99b3-4a0e-bad7-b6879c7e7e3f",
  "3bd25ff4-83fa-45de-b97b-1187e164fa97",
];

const PRODUCT_IDS = [
  "7d1c991d-2f17-4f5a-93e5-10d841f84e8d",
  "0e0f29b3-0e5c-42ea-b4e6-9dc9d4933cb9",
  "a0fb453d-8f90-4096-8c2d-f6c38bba7c5d",
  "f77c34da-a575-4d53-8db6-498ef989a0ac",
];

const PEOPLE = [
  "Aruzhan Sadyk",
  "Miras Tulegen",
  "Dina Omar",
  "Roman Vassilchenko",
];

const DOMAINS = ["orqflow.dev", "qara.dev", "example.com"];

export function randomPayloadText(
  schema?: JSONSchema,
  fallback?: Record<string, unknown>,
) {
  return formatJSON(randomPayload(schema, fallback));
}

export function validatePayloadText(
  body: string,
  schema?: JSONSchema,
): PayloadValidation {
  let payload: unknown;
  try {
    payload = JSON.parse(body);
  } catch (error) {
    return {
      valid: false,
      issues: [
        error instanceof Error ? error.message : "Payload must be valid JSON.",
      ],
    };
  }

  if (!isPlainObject(payload)) {
    return { valid: false, issues: ["Payload must be a JSON object."] };
  }

  const issues = validateValue(payload, schema, "payload");
  return { valid: issues.length === 0, issues };
}

function randomPayload(
  schema?: JSONSchema,
  fallback?: Record<string, unknown>,
): Record<string, unknown> {
  if (!schema || schema.type !== "object") {
    return fallback && Object.keys(fallback).length > 0
      ? randomizeFallback(fallback)
      : {};
  }

  const properties = readProperties(schema);
  const required = readRequired(schema);
  const keys = required.length > 0 ? required : Object.keys(properties);
  const payload: Record<string, unknown> = {};

  for (const key of keys) {
    payload[key] = randomValue(key, properties[key]);
  }

  return payload;
}

function randomizeFallback(input: Record<string, unknown>) {
  const payload: Record<string, unknown> = {};
  for (const [key, value] of Object.entries(input)) {
    payload[key] = randomFallbackValue(key, value);
  }
  return payload;
}

function randomValue(fieldName: string, schema: unknown): unknown {
  if (!isPlainObject(schema)) {
    return randomFallbackValue(fieldName, undefined);
  }

  const type = schema.type;
  if (type === "array") {
    const length = fieldName === "items" ? randomInt(2, 4) : randomInt(1, 3);
    return Array.from({ length }, () =>
      randomValue(singular(fieldName), schema.items),
    );
  }
  if (type === "object") {
    return randomPayload(schema);
  }
  if (type === "integer") {
    return fieldName === "quantity" ? randomInt(1, 5) : randomInt(1, 99);
  }
  if (type === "number") {
    return Number((randomInt(1200, 25000) / 100).toFixed(2));
  }
  if (type === "boolean") {
    return Math.random() > 0.25;
  }
  if (type === "string") {
    return randomString(fieldName, schema.format);
  }

  return randomFallbackValue(fieldName, undefined);
}

function randomFallbackValue(fieldName: string, value: unknown): unknown {
  if (Array.isArray(value)) {
    return value.length > 0
      ? Array.from({ length: randomInt(2, 4) }, () =>
          randomFallbackValue(singular(fieldName), value[0]),
        )
      : [];
  }
  if (isPlainObject(value)) {
    return randomizeFallback(value);
  }
  if (typeof value === "number") {
    return randomInt(1, 10);
  }
  if (typeof value === "boolean") {
    return Math.random() > 0.25;
  }
  return randomString(fieldName);
}

function randomString(fieldName: string, format?: unknown) {
  if (format === "uuid" || fieldName.endsWith("_id") || fieldName === "id") {
    return randomUUID(fieldName);
  }
  if (fieldName.includes("email")) {
    const name = sample(PEOPLE).toLowerCase().replaceAll(" ", ".");
    return `${name}@${sample(DOMAINS)}`;
  }
  if (fieldName.includes("name")) {
    return sample(PEOPLE);
  }
  if (fieldName.includes("comment")) {
    return "Approved after operator review.";
  }
  if (fieldName.includes("status")) {
    return "pending";
  }
  return `${fieldName}_${randomInt(100, 999)}`;
}

function randomUUID(fieldName: string) {
  if (fieldName === "customer_id") {
    return sample(CUSTOMER_IDS);
  }
  if (fieldName === "product_id") {
    return sample(PRODUCT_IDS);
  }
  const cryptoWithUUID = globalThis.crypto as Crypto & {
    randomUUID?: () => string;
  };
  if (typeof cryptoWithUUID.randomUUID === "function") {
    return cryptoWithUUID.randomUUID();
  }
  return "10000000-1000-4000-8000-100000000000".replace(/[018]/g, (char) =>
    (Number(char) ^ ((Math.random() * 16) >> (Number(char) / 4))).toString(16),
  );
}

function validateValue(
  value: unknown,
  schema: unknown,
  path: string,
): string[] {
  if (!isPlainObject(schema)) {
    return [];
  }

  const type = schema.type;
  if (type && !matchesType(type, value)) {
    return [`${path} must be ${type}.`];
  }

  if (type === "object") {
    if (!isPlainObject(value)) {
      return [`${path} must be an object.`];
    }
    return validateObject(value, schema, path);
  }

  if (type === "array") {
    if (!Array.isArray(value)) {
      return [`${path} must be an array.`];
    }
    return value.flatMap((item, index) =>
      validateValue(item, schema.items, `${path}[${index}]`),
    );
  }

  if (schema.format === "uuid" && typeof value === "string") {
    return isUUID(value) ? [] : [`${path} must be a UUID.`];
  }

  return [];
}

function validateObject(
  value: Record<string, unknown>,
  schema: JSONSchema,
  path: string,
) {
  const issues: string[] = [];
  const properties = readProperties(schema);

  for (const field of readRequired(schema)) {
    if (!(field in value)) {
      issues.push(`${path}.${field} is required.`);
    }
  }

  for (const [field, childSchema] of Object.entries(properties)) {
    if (field in value) {
      issues.push(
        ...validateValue(value[field], childSchema, `${path}.${field}`),
      );
    }
  }

  return issues;
}

function matchesType(type: unknown, value: unknown) {
  switch (type) {
    case "object":
      return isPlainObject(value);
    case "array":
      return Array.isArray(value);
    case "string":
      return typeof value === "string";
    case "integer":
      return typeof value === "number" && Number.isInteger(value);
    case "number":
      return typeof value === "number";
    case "boolean":
      return typeof value === "boolean";
    default:
      return true;
  }
}

function readProperties(schema: JSONSchema) {
  return isPlainObject(schema.properties) ? schema.properties : {};
}

function readRequired(schema: JSONSchema) {
  return Array.isArray(schema.required)
    ? schema.required.filter(
        (field): field is string => typeof field === "string",
      )
    : [];
}

function isPlainObject(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function isUUID(value: string) {
  return /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i.test(
    value,
  );
}

function singular(value: string) {
  return value.endsWith("s") ? value.slice(0, -1) : value;
}

function sample<T>(items: T[]) {
  return items[randomInt(0, items.length - 1)];
}

function randomInt(min: number, max: number) {
  return Math.floor(Math.random() * (max - min + 1)) + min;
}
