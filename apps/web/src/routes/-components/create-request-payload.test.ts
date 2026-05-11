import { describe, expect, it } from "vitest";

import {
  randomPayloadText,
  validatePayloadText,
} from "./create-request-payload";

const createOrderSchema = {
  type: "object",
  required: ["customer_id", "items"],
  properties: {
    customer_id: { type: "string", format: "uuid" },
    items: {
      type: "array",
      items: {
        type: "object",
        required: ["product_id", "quantity"],
        properties: {
          product_id: { type: "string", format: "uuid" },
          quantity: { type: "integer" },
        },
      },
    },
  },
};

describe("create request payload helpers", () => {
  it("generates valid schema-shaped payloads", () => {
    const payload = randomPayloadText(createOrderSchema);
    const parsed = JSON.parse(payload) as {
      customer_id?: unknown;
      items?: Array<{ product_id?: unknown; quantity?: unknown }>;
    };

    expect(typeof parsed.customer_id).toBe("string");
    expect(parsed.items?.length).toBeGreaterThan(1);
    expect(typeof parsed.items?.[0]?.product_id).toBe("string");
    expect(Number.isInteger(parsed.items?.[0]?.quantity)).toBe(true);
    expect(validatePayloadText(payload, createOrderSchema)).toEqual({
      valid: true,
      issues: [],
    });
  });

  it("reports JSON and schema validation errors", () => {
    expect(validatePayloadText("{", createOrderSchema).valid).toBe(false);
    expect(validatePayloadText("{}", createOrderSchema).issues).toContain(
      "payload.customer_id is required.",
    );
    expect(
      validatePayloadText(
        JSON.stringify({ customer_id: "bad-id", items: [] }),
        createOrderSchema,
      ).issues,
    ).toContain("payload.customer_id must be a UUID.");
  });
});
