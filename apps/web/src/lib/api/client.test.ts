import { afterEach, describe, expect, it, vi } from "vitest";

import { api } from "./client";

describe("API client POST requests", () => {
  afterEach(() => vi.unstubAllGlobals());

  it("forwards business key headers and surfaces API errors", async () => {
    const fetchMock = vi.fn().mockResolvedValue(
      new Response(JSON.stringify({ error: { message: "Input is invalid" } }), {
        status: 400,
        statusText: "Bad Request",
      }),
    );
    vi.stubGlobal("fetch", fetchMock);

    await expect(
      api.post(
        "/api/v1/workflows/sample/requests",
        { orderId: "A-42" },
        { headers: { "X-OrqFlow-Business-Key": "order-A-42" } },
      ),
    ).rejects.toThrow("Input is invalid");

    expect(fetchMock).toHaveBeenCalledWith(
      expect.any(URL),
      expect.objectContaining({
        method: "POST",
        body: JSON.stringify({ orderId: "A-42" }),
        headers: expect.objectContaining({
          "X-OrqFlow-Business-Key": "order-A-42",
        }),
      }),
    );
  });
});
