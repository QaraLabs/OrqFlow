import { describe, expect, it } from "vitest";

import { parseRequestPayload } from "./runtime-header";

describe("parseRequestPayload", () => {
  it("accepts JSON objects", () => {
    expect(parseRequestPayload('{"orderId":"A-42","approved":true}')).toEqual({
      orderId: "A-42",
      approved: true,
    });
  });

  it("returns a clear error for malformed JSON", () => {
    expect(() => parseRequestPayload('{"orderId":')).toThrow(
      "Enter valid JSON before starting the request.",
    );
  });

  it.each(["null", "[]", '"text"', "12"])(
    "rejects non-object input %s",
    (source) => {
      expect(() => parseRequestPayload(source)).toThrow(
        "Request input must be a JSON object.",
      );
    },
  );
});
