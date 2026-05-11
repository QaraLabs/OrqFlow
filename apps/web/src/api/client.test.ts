import { afterEach, describe, expect, it, vi } from "vitest";

import { getJSON, postJSON, putJSON, requestJSON } from "./client";

describe("api client", () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  it("uses requestJSON for GET, POST, and PUT helpers", async () => {
    const fetch = vi.fn().mockImplementation(() => jsonResponse({ ok: true }));
    vi.stubGlobal("fetch", fetch);

    await expect(getJSON("/api/get")).resolves.toEqual({ ok: true });
    await expect(postJSON("/api/post", { a: 1 })).resolves.toEqual({
      ok: true,
    });
    await expect(putJSON("/api/put", { b: 2 })).resolves.toEqual({ ok: true });

    expect(fetch.mock.calls).toEqual([
      ["/api/get", undefined],
      [
        "/api/post",
        {
          method: "POST",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ a: 1 }),
        },
      ],
      [
        "/api/put",
        {
          method: "PUT",
          headers: { "Content-Type": "application/json" },
          body: JSON.stringify({ b: 2 }),
        },
      ],
    ]);
  });

  it("surfaces backend error envelope messages", async () => {
    vi.stubGlobal(
      "fetch",
      vi.fn().mockResolvedValue(
        new Response(JSON.stringify({ error: { message: "bad request" } }), {
          status: 400,
          statusText: "Bad Request",
        }),
      ),
    );

    await expect(requestJSON("/api/error")).rejects.toThrow("bad request");
  });
});

function jsonResponse(payload: unknown) {
  return new Response(JSON.stringify(payload), {
    status: 200,
    headers: { "Content-Type": "application/json" },
  });
}
