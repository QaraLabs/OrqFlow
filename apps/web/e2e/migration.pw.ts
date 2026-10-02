import { expect, test } from "@playwright/test";
import { mkdir, readFile } from "node:fs/promises";
import { resolve } from "node:path";

const apiURL = process.env.ORQFLOW_URL ?? "http://127.0.0.1:17400";
const evidence = resolve(import.meta.dirname, "../../..", ".orqflow/evidence");

test("imported BPMN runs through generated Go workers and operator actions", async ({
  page,
  request,
}) => {
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await mkdir(evidence, { recursive: true });
  const source = await readFile(
    resolve(
      import.meta.dirname,
      "../../..",
      "examples/migration/order.orq.json",
    ),
    "utf8",
  );
  const deployment = await request.post(`${apiURL}/api/v1/deployments`, {
    data: {
      activate: true,
      source: {
        type: "local",
        path: "examples/migration/order.orq.json",
        content: source,
      },
    },
  });
  expect(deployment.status(), await deployment.text()).toBe(201);

  await page.addInitScript(() => {
    localStorage.setItem("orqflow.operator.workflowId", "OrderFulfillment");
  });
  await page.goto("/");
  await expect(
    page.getByRole("heading", { name: "OrderFulfillment", exact: true }),
  ).toBeVisible();
  await expect(page.locator(".react-flow__node")).toHaveCount(17);
  await page.screenshot({
    path: resolve(evidence, "01-imported-graph.png"),
    fullPage: true,
  });

  await page
    .getByRole("button", { name: "Start Request", exact: true })
    .click();
  const start = page.getByRole("dialog");
  await start
    .getByLabel("Request JSON")
    .fill('{"orderId":"review-order","amount":125}');
  await start
    .getByLabel("Business key (optional)")
    .fill(`review-order-${Date.now()}`);
  const createdResponse = page.waitForResponse(
    (response) =>
      response.url().endsWith("/workflows/OrderFulfillment/requests") &&
      response.request().method() === "POST",
  );
  await start
    .getByRole("button", { name: "Start Request", exact: true })
    .click();
  const created = await (await createdResponse).json();
  expect(created.requestId).toBeTruthy();
  const getRequest = async () =>
    (
      await request.get(`${apiURL}/api/v1/requests/${created.requestId}`)
    ).json();
  await expect
    .poll(
      async () => {
        const current = await getRequest();
        expect(current.incident, JSON.stringify(current.incident)).toBeFalsy();
        return current.activeExecutions.some(
          (execution: { blockId: string; waitingTopic?: string }) =>
            execution.blockId === "approval" &&
            execution.waitingTopic === "dispatch-approved",
        );
      },
      { timeout: 25_000 },
    )
    .toBe(true);
  await expect(
    page.getByRole("button", { name: `Open request ${created.requestId}` }),
  ).toBeVisible();
  await page.screenshot({
    path: resolve(evidence, "02-waiting-for-message.png"),
    fullPage: true,
  });
  await page
    .getByRole("button", { name: `Open request ${created.requestId}` })
    .click();
  await expect(
    page.getByRole("button", { name: "Send message" }),
  ).toBeVisible();
  await page.screenshot({
    path: resolve(evidence, "03-request-details.png"),
    fullPage: true,
  });
  await page.getByRole("button", { name: "Send message" }).click();
  await expect.poll(async () => (await getRequest()).status).toBe("completed");
  const completed = await getRequest();
  expect(completed.context).toMatchObject({
    inventoryReserved: true,
    paymentCharged: true,
    dispatched: true,
  });
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "Close", exact: true })
    .click();
  await page.getByRole("tab", { name: /History/ }).click();
  await expect(
    page.getByRole("button", { name: `Open request ${created.requestId}` }),
  ).toBeVisible();
  await page.screenshot({
    path: resolve(evidence, "04-completed.png"),
    fullPage: true,
  });

  const declinedResponse = await request.post(
    `${apiURL}/api/v1/workflows/OrderFulfillment/requests`,
    { data: { orderId: "declined-order", amount: 80, paymentMode: "decline" } },
  );
  expect(declinedResponse.status()).toBe(201);
  const declined = await declinedResponse.json();
  await expect
    .poll(
      async () => {
        const current = await (
          await request.get(`${apiURL}/api/v1/requests/${declined.requestId}`)
        ).json();
        expect(current.incident, JSON.stringify(current.incident)).toBeFalsy();
        return current.status;
      },
      { timeout: 25_000 },
    )
    .toBe("completed");
  const cancelled = await (
    await request.get(`${apiURL}/api/v1/requests/${declined.requestId}`)
  ).json();
  expect(cancelled.context.cancellationNotified).toBe(true);
  expect(cancelled.context.dispatched).toBeUndefined();
  await page
    .getByRole("button", { name: `Open request ${declined.requestId}` })
    .click();
  await expect(page.getByRole("dialog")).toBeVisible();
  await page.screenshot({
    path: resolve(evidence, "05-business-error-boundary.png"),
    fullPage: true,
  });
  expect(errors).toEqual([]);
});
