import { expect, test } from "@playwright/test";
import { mkdir } from "node:fs/promises";
import { resolve } from "node:path";

const apiURL = process.env.ORQFLOW_URL ?? "http://127.0.0.1:17400";
const evidence = resolve(import.meta.dirname, "../../..", ".orqflow/evidence");

test("operator recovers an incident and the stale worker stays fenced", async ({
  page,
  request,
}) => {
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await mkdir(evidence, { recursive: true });
  const workflowId = "IncidentRecovery";
  const graph = {
    schemaVersion: "orqflow/v1",
    semantics: "bpmn",
    name: workflowId,
    entry: {},
    blocks: [
      {
        id: "start",
        title: "Payment received",
        kind: "start",
        input: {},
        outgoing: [{ id: "a", from: "start", to: "charge" }],
      },
      {
        id: "charge",
        title: "Charge account",
        kind: "service",
        topic: "review.recovery-charge",
        input: {},
        outgoing: [{ id: "b", from: "charge", to: "end" }],
      },
      {
        id: "end",
        title: "Payment complete",
        kind: "end",
        endStatus: "token",
        input: {},
      },
    ],
  };
  const deployed = await request.post(`${apiURL}/api/v1/deployments`, {
    data: {
      activate: true,
      source: {
        type: "local",
        path: "recovery.orq.json",
        content: JSON.stringify(graph),
      },
    },
  });
  expect(deployed.status(), await deployed.text()).toBe(201);
  const response = await request.post(
    `${apiURL}/api/v1/workflows/${workflowId}/requests`,
    { data: { amount: 125 } },
  );
  expect(response.status()).toBe(201);
  const created = await response.json();
  const current = async () =>
    (
      await request.get(`${apiURL}/api/v1/requests/${created.requestId}`)
    ).json();
  const activate = async () => {
    let jobs: {
      idempotencyKey: string;
      leaseToken: string;
      executionId: string;
    }[] = [];
    await expect
      .poll(async () => {
        const result = await request.post(`${apiURL}/api/v1/jobs/activate`, {
          data: {
            workerId: "browser-recovery",
            topics: ["review.recovery-charge"],
            maxJobs: 1,
            leaseDurationMs: 30000,
            requestTimeoutMs: 1,
          },
        });
        expect(result.status()).toBe(200);
        jobs = await result.json();
        return jobs.length;
      })
      .toBe(1);
    return jobs[0];
  };
  const original = await activate();
  const failed = await request.post(
    `${apiURL}/api/v1/jobs/${encodeURIComponent(original.idempotencyKey)}/fail`,
    {
      data: {
        leaseToken: original.leaseToken,
        error: "Payment provider temporarily unavailable",
      },
    },
  );
  expect(failed.status()).toBe(200);
  await expect
    .poll(async () => (await current()).status)
    .toBe("incident_restartable");
  await page.addInitScript(
    (id) => localStorage.setItem("orqflow.operator.workflowId", id),
    workflowId,
  );
  await page.goto("/");
  await page.getByRole("tab", { name: /Incidents/ }).click();
  await page
    .getByRole("button", { name: `Open request ${created.requestId}` })
    .click();
  const details = page.getByRole("dialog");
  await expect(
    details.getByText("Payment provider temporarily unavailable", {
      exact: true,
    }),
  ).toBeVisible();
  await page.screenshot({
    path: resolve(evidence, "10-recoverable-incident.png"),
    fullPage: true,
  });
  await details.getByRole("button", { name: "Restart", exact: true }).click();
  const fresh = await activate();
  expect(fresh.executionId).toBe(original.executionId);
  expect(fresh.leaseToken).not.toBe(original.leaseToken);
  const stale = await request.post(
    `${apiURL}/api/v1/jobs/${encodeURIComponent(original.idempotencyKey)}/complete`,
    { data: { leaseToken: original.leaseToken, output: { charged: false } } },
  );
  expect(stale.status()).toBe(409);
  const completed = await request.post(
    `${apiURL}/api/v1/jobs/${encodeURIComponent(fresh.idempotencyKey)}/complete`,
    { data: { leaseToken: fresh.leaseToken, output: { charged: true } } },
  );
  expect(completed.status()).toBe(200);
  await expect.poll(async () => (await current()).status).toBe("completed");
  expect((await current()).context.charged).toBe(true);
  await expect(
    details.getByRole("button", { name: "Restart", exact: true }),
  ).toHaveCount(0);
  await page.screenshot({
    path: resolve(evidence, "11-recovered-request.png"),
    fullPage: true,
  });
  expect(errors).toEqual([]);
});
