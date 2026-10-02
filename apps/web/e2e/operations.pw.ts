import { expect, test } from "@playwright/test";
import { mkdir } from "node:fs/promises";
import { resolve } from "node:path";

const apiURL = process.env.ORQFLOW_URL ?? "http://127.0.0.1:17400";
const evidence = resolve(import.meta.dirname, "../../..", ".orqflow/evidence");

// Runs against the real API and PostgreSQL: no intercepted network responses.
test("version migration, human task, early message and pinned debugger", async ({
  page,
  request,
}) => {
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await mkdir(evidence, { recursive: true });
  const workflowId = "OperationsReview";
  const graph = {
    schemaVersion: "orqflow/v1",
    semantics: "bpmn",
    name: workflowId,
    entry: {},
    blocks: [
      {
        id: "start",
        title: "Review begins",
        kind: "start",
        input: {},
        outgoing: [{ id: "a", from: "start", to: "review" }],
      },
      {
        id: "review",
        title: "Review application",
        kind: "task",
        sourceKind: "userTask",
        task: "review.application",
        mode: "manual",
        input: {},
        humanTask: {
          candidateGroups: "reviewers",
          formKey: "application-review",
        },
        outgoing: [{ id: "b", from: "review", to: "confirmation" }],
      },
      {
        id: "confirmation",
        title: "Wait for confirmation",
        kind: "receive",
        topic: "confirmed",
        input: {},
        outgoing: [{ id: "c", from: "confirmation", to: "end" }],
      },
      {
        id: "end",
        title: "Review complete",
        kind: "end",
        endStatus: "token",
        input: {},
      },
    ],
  };
  const deploy = async (definition: unknown) => {
    const response = await request.post(`${apiURL}/api/v1/deployments`, {
      data: {
        activate: true,
        source: {
          type: "local",
          path: "operations.orq.json",
          content: JSON.stringify(definition),
        },
      },
    });
    expect(response.status(), await response.text()).toBe(201);
    return response.json();
  };
  const v1 = await deploy(graph);
  const createdResponse = await request.post(
    `${apiURL}/api/v1/workflows/${workflowId}/requests`,
    { data: { application: "demo", amount: 125 } },
  );
  expect(createdResponse.status(), await createdResponse.text()).toBe(201);
  const created = await createdResponse.json();
  const getRequest = async () =>
    (
      await request.get(`${apiURL}/api/v1/requests/${created.requestId}`)
    ).json();
  await expect
    .poll(async () =>
      (await getRequest()).activeExecutions.some(
        (item: { taskId?: string }) => item.taskId,
      ),
    )
    .toBe(true);

  const v2graph = structuredClone(graph);
  v2graph.blocks[3].title = "Approved and confirmed";
  const v2 = await deploy(v2graph);
  expect(v1.snapshot.snapshotId).not.toBe(v2.snapshot.snapshotId);
  expect((await getRequest()).workflowSnapshotId).toBe(v1.snapshot.snapshotId);

  await page.addInitScript(
    (id) => localStorage.setItem("orqflow.operator.workflowId", id),
    workflowId,
  );
  await page.goto("/");
  await expect(
    page.getByRole("heading", { name: workflowId, exact: true }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Compare versions" }).click();
  const comparison = page.getByRole("dialog");
  await expect(
    comparison.getByText("Presentation changes", { exact: true }),
  ).toBeVisible();
  await expect(
    comparison.getByText("No executable changes", { exact: true }),
  ).toBeVisible();
  await page.screenshot({
    path: resolve(evidence, "06-version-comparison.png"),
    fullPage: true,
  });
  await comparison.getByRole("button", { name: "Close", exact: true }).click();

  await page
    .getByRole("button", { name: `Open request ${created.requestId}` })
    .click();
  const details = page.getByRole("dialog");
  await expect(
    details.getByText(`Snapshot ${v1.snapshot.snapshotId}`, { exact: true }),
  ).toBeVisible();
  await details.getByRole("button", { name: "Preview migration" }).click();
  await expect(
    details.getByRole("button", { name: "Apply verified migration" }),
  ).toBeEnabled();
  await page.screenshot({
    path: resolve(evidence, "07-migration-preview.png"),
    fullPage: true,
  });
  await details
    .getByRole("button", { name: "Apply verified migration" })
    .click();
  await expect
    .poll(async () => (await getRequest()).workflowSnapshotId)
    .toBe(v2.snapshot.snapshotId);
  await details.getByRole("tab", { name: "Executions & variables" }).click();
  await details.getByRole("button", { name: "Show variable values" }).click();
  await expect(
    details
      .getByRole("tabpanel", { name: "Executions & variables" })
      .getByText('"application": "demo"', { exact: false }),
  ).toBeVisible();
  await page.screenshot({
    path: resolve(evidence, "08-execution-debugger.png"),
    fullPage: true,
  });
  await details.getByRole("button", { name: "Close", exact: true }).click();

  const earlyMessage = {
    workflowId,
    messageId: `confirmation-${created.requestId}`,
    requestId: created.requestId,
    ttlSeconds: 3600,
    payload: { confirmedBy: "reviewer" },
  };
  const published = await request.post(`${apiURL}/api/v1/messages/confirmed`, {
    data: earlyMessage,
  });
  expect(published.status(), await published.text()).toBe(202);
  expect((await published.json()).status).toBe("pending");

  await page.getByRole("tab", { name: "Human tasks", exact: true }).click();
  await expect(
    page.getByText("Review application", { exact: true }),
  ).toBeVisible();
  await page.getByRole("button", { name: "Open task", exact: true }).click();
  const task = page.getByRole("dialog");
  await task.getByLabel("Assignee", { exact: true }).fill("reviewer");
  const assigned = page.waitForResponse(
    (response) =>
      response.url().endsWith("/claim") &&
      response.request().method() === "POST",
  );
  await task.getByRole("button", { name: "Assign", exact: true }).click();
  expect((await assigned).status()).toBe(200);
  await task
    .getByLabel("Completion data")
    .fill('{"approved":true,"comment":"Reviewed in the operator workspace"}');
  await page.screenshot({
    path: resolve(evidence, "09-human-task.png"),
    fullPage: true,
  });
  await task
    .getByRole("button", { name: "Complete task", exact: true })
    .click();
  await expect.poll(async () => (await getRequest()).status).toBe("completed");
  const final = await getRequest();
  expect(final.context).toMatchObject({
    approved: true,
    confirmedBy: "reviewer",
  });
  const duplicate = await request.post(`${apiURL}/api/v1/messages/confirmed`, {
    data: earlyMessage,
  });
  expect(duplicate.status()).toBe(202);
  expect((await duplicate.json()).status).toBe("consumed");
  await expect(page.getByText("No pending human tasks.")).toBeVisible();
  expect(errors).toEqual([]);
});
