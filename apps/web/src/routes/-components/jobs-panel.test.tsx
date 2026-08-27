import { act } from "react";
import ReactDOMClient from "react-dom/client";
import { afterEach, describe, expect, it } from "vitest";

import type { ServiceJob } from "./types";

import { JobsPanel, shortJobId, summarizeJobs } from "./jobs-panel";

const baseJob: ServiceJob = {
  idempotencyKey: "job-1234567890abcdef",
  requestId: "req-1234567890abcdef",
  executionId: "exec-1",
  blockId: "charge-card",
  topic: "payments.charge",
  status: "available",
  attempt: 2,
  availableAt: "2026-05-08T00:03:00Z",
  createdAt: "2026-05-08T00:00:00Z",
  updatedAt: "2026-05-08T00:02:00Z",
};

let cleanup: (() => void) | null = null;

afterEach(() => {
  cleanup?.();
  cleanup = null;
});

describe("jobs panel helpers", () => {
  it("summarizes queue counts by status and worker presence", () => {
    expect(
      summarizeJobs([
        baseJob,
        {
          ...baseJob,
          idempotencyKey: "job-2",
          status: "leased",
          workerId: "worker-a",
        },
        {
          ...baseJob,
          idempotencyKey: "job-3",
          status: "failed",
          workerId: "worker-a",
        },
        {
          ...baseJob,
          idempotencyKey: "job-4",
          status: "leased",
          workerId: "worker-b",
        },
      ]),
    ).toEqual({
      available: 1,
      leased: 2,
      failed: 1,
      workers: 2,
    });
  });

  it("shortens long job ids for table display", () => {
    expect(shortJobId("job-1234567890abcdef")).toBe("job-1234...cdef");
    expect(shortJobId("job-short")).toBe("job-short");
  });
});

describe("jobs panel", () => {
  it("renders queue rows and fallback worker text", async () => {
    const container = document.createElement("div");
    document.body.appendChild(container);
    const root = ReactDOMClient.createRoot(container);

    await act(async () => {
      root.render(<JobsPanel isLoading={false} jobs={[baseJob]} />);
    });

    expect(container.textContent).toContain("Service Jobs");
    expect(container.textContent).toContain("payments.charge");
    expect(container.textContent).toContain("unleased");

    cleanup = () => {
      act(() => {
        root.unmount();
      });
      container.remove();
    };
  });
});
