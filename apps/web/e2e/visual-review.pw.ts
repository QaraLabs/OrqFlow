import type { Locator, Page } from "@playwright/test";

import { expect, test } from "@playwright/test";
import { mkdir } from "node:fs/promises";
import { resolve } from "node:path";

const apiURL = process.env.ORQFLOW_URL ?? "http://127.0.0.1:17410";
const evidence = resolve(import.meta.dirname, "../../..", ".orqflow/evidence");

test("operator workflows remain readable and usable at desktop and mobile widths", async ({
  page,
  request,
}) => {
  const pageErrors: string[] = [];
  page.on("pageerror", (error) => pageErrors.push(error.message));
  await mkdir(evidence, { recursive: true });

  const workflowId = "UIVisualReview";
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
        outgoing: [{ id: "edge-start-review", from: "start", to: "review" }],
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
        outgoing: [{ id: "edge-review-end", from: "review", to: "end" }],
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
  const deployed = await request.post(`${apiURL}/api/v1/deployments`, {
    data: {
      activate: true,
      source: {
        type: "local",
        path: "ui-visual-review.orq.json",
        content: JSON.stringify(graph),
      },
    },
  });
  expect(deployed.status(), await deployed.text()).toBe(201);

  await page.addInitScript(
    (id) => localStorage.setItem("orqflow.operator.workflowId", id),
    workflowId,
  );
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.goto("/");
  await expect(page.getByRole("heading", { name: workflowId })).toBeVisible();
  await expect(page.getByRole("link", { name: "Jobs" })).toBeVisible();
  await expect(page.getByRole("link", { name: "Modeler" })).toBeVisible();
  await assertNoHorizontalOverflow(page, "desktop console");
  await page.screenshot({
    path: resolve(evidence, "ui-review-console-desktop.png"),
    fullPage: true,
  });

  const startTrigger = page.getByRole("button", {
    name: "Start Request",
    exact: true,
  });
  await startTrigger.click();
  const startDialog = page.getByRole("dialog");
  await expect(startDialog).toBeVisible();
  await expect(startDialog.getByLabel("Request JSON")).toBeFocused();
  await startDialog.getByLabel("Request JSON").fill("{");
  await startDialog.getByRole("button", { name: "Start Request" }).click();
  await expect(
    startDialog.getByText("Enter valid JSON before starting the request."),
  ).toBeVisible();
  await assertDialogFitsViewport(page, startDialog, "desktop start dialog");
  await page.screenshot({
    path: resolve(evidence, "ui-review-start-dialog-desktop.png"),
    fullPage: true,
  });
  await page.keyboard.press("Escape");
  await expect(startDialog).toBeHidden();
  await expect(startTrigger).toBeFocused();

  await startTrigger.click();
  const createDialog = page.getByRole("dialog");
  await createDialog
    .getByLabel("Request JSON")
    .fill('{"case":"visual-review"}');
  const businessKey = `visual-review-${Date.now()}`;
  await createDialog.getByLabel("Business key (optional)").fill(businessKey);
  await createDialog.getByRole("button", { name: "Start Request" }).click();
  await page
    .getByRole("textbox", { name: "Filter by request id, customer, or status" })
    .fill(businessKey);
  const requestButton = page.getByRole("button", { name: /^Open request / });
  await expect(requestButton).toBeVisible();
  const requestName = await requestButton.getAttribute("aria-label");
  expect(requestName).toBeTruthy();
  await requestButton.click();

  const details = page.getByRole("dialog");
  await expect(details).toBeVisible();
  await expect(
    details.getByRole("heading", { name: "Request Details" }),
  ).toBeVisible();
  await assertDialogFitsViewport(page, details, "desktop request details");
  await page.screenshot({
    path: resolve(evidence, "ui-review-request-details-desktop.png"),
    fullPage: true,
  });
  await details.getByRole("button", { name: "Close", exact: true }).click();
  await expect(requestButton).toBeFocused();

  await page.getByRole("link", { name: "Jobs" }).click();
  await expect(
    page.getByRole("heading", { name: "Service Jobs" }),
  ).toBeVisible();
  await expect(page.getByText("Recent Queue", { exact: true })).toBeVisible();
  await assertNoHorizontalOverflow(page, "desktop jobs");
  await page.screenshot({
    path: resolve(evidence, "ui-review-jobs-desktop.png"),
    fullPage: true,
  });

  await page.goto(`/swagger?workflowId=${encodeURIComponent(workflowId)}`);
  await expect(
    page.getByRole("heading", { name: "API Reference" }),
  ).toBeVisible();
  await expect(page.locator(".swagger-ui")).toBeVisible();
  await assertNoHorizontalOverflow(page, "desktop API reference");
  await page.screenshot({
    path: resolve(evidence, "ui-review-swagger-desktop.png"),
    fullPage: true,
  });

  await page.goto("/modeler");
  await expect(
    page.getByRole("heading", { name: "Workflow modeler" }),
  ).toBeVisible();
  await expect(page.getByRole("link", { name: "Console" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Validate" })).toBeVisible();
  await expect(page.getByRole("button", { name: "Deploy" })).toBeDisabled();
  await assertNoHorizontalOverflow(page, "desktop modeler");
  await page.screenshot({
    path: resolve(evidence, "ui-review-modeler-desktop.png"),
    fullPage: true,
  });
  await page.getByRole("button", { name: "Add Exclusive gateway" }).click();
  const exclusiveGateway = page
    .locator(".react-flow__node")
    .filter({ hasText: "Exclusive gateway" });
  await expect(exclusiveGateway).toBeVisible();
  await assertElementReachable(exclusiveGateway, "desktop exclusive gateway");
  await page.screenshot({
    path: resolve(evidence, "ui-review-modeler-gateway.png"),
    fullPage: true,
  });
  const undo = page.getByRole("button", { name: "Undo" });
  const redo = page.getByRole("button", { name: "Redo" });
  await expect(undo).toBeEnabled();
  await undo.click();
  await expect(redo).toBeEnabled();
  await redo.click();

  await page.setViewportSize({ width: 390, height: 844 });
  await page.reload();
  await expect(
    page.getByRole("heading", { name: "Workflow modeler" }),
  ).toBeVisible();
  await assertElementFitsViewport(
    page,
    page.getByRole("button", { name: "Add Start" }),
    "mobile modeler palette action",
  );
  await assertElementReachable(
    page.getByRole("button", { name: "Add Start" }),
    "mobile modeler palette action",
  );
  await assertNoHorizontalOverflow(page, "mobile modeler");
  await page.screenshot({
    path: resolve(evidence, "ui-review-modeler-mobile.png"),
    fullPage: true,
  });

  await page.goto("/jobs");
  await expect(page.getByText("Recent Queue", { exact: true })).toBeVisible();
  await assertNoHorizontalOverflow(page, "mobile jobs");
  await page.screenshot({
    path: resolve(evidence, "ui-review-jobs-mobile.png"),
    fullPage: true,
  });

  await page.goto(`/swagger?workflowId=${encodeURIComponent(workflowId)}`);
  await expect(
    page.getByRole("heading", { name: "API Reference" }),
  ).toBeVisible();
  await expect(page.locator(".swagger-ui")).toBeVisible();
  await assertNoHorizontalOverflow(page, "mobile API reference");
  await page.screenshot({
    path: resolve(evidence, "ui-review-swagger-mobile.png"),
    fullPage: true,
  });

  await page.setViewportSize({ width: 390, height: 844 });
  await page.goto("/");
  await expect(page.getByRole("heading", { name: workflowId })).toBeVisible();
  await assertElementFitsViewport(
    page,
    page.getByRole("link", { name: "Modeler" }),
    "mobile Modeler navigation",
  );
  await assertElementFitsViewport(
    page,
    page.getByRole("button", { name: "Configure control token" }),
    "mobile control-token button",
  );
  await assertElementFitsViewport(
    page,
    page.getByRole("button", { name: /Switch to .* theme/ }),
    "mobile theme button",
  );
  await assertNoHorizontalOverflow(page, "mobile console");
  await page.screenshot({
    path: resolve(evidence, "ui-review-console-mobile.png"),
    fullPage: true,
  });

  const mobileStartTrigger = page.getByRole("button", {
    name: "Start Request",
    exact: true,
  });
  await mobileStartTrigger.click();
  const mobileDialog = page.getByRole("dialog");
  await assertDialogFitsViewport(page, mobileDialog, "mobile start dialog");
  await page.screenshot({
    path: resolve(evidence, "ui-review-start-dialog-mobile.png"),
    fullPage: true,
  });
  await page.keyboard.press("Escape");

  expect(pageErrors).toEqual([]);
  const video = page.video();
  await page.close();
  if (video) {
    await video.saveAs(resolve(evidence, "ui-review-walkthrough.webm"));
  }
});

async function assertNoHorizontalOverflow(page: Page, label: string) {
  const dimensions = await page.evaluate(() => ({
    viewport: document.documentElement.clientWidth,
    document: document.documentElement.scrollWidth,
    body: document.body.scrollWidth,
  }));
  expect(
    dimensions.document,
    `${label}: document width ${JSON.stringify(dimensions)}`,
  ).toBeLessThanOrEqual(dimensions.viewport);
  expect(
    dimensions.body,
    `${label}: body width ${JSON.stringify(dimensions)}`,
  ).toBeLessThanOrEqual(dimensions.viewport);
}

async function assertElementFitsViewport(
  page: Page,
  element: Locator,
  label: string,
) {
  const bounds = await element.boundingBox();
  expect(bounds, `${label}: element has no box`).not.toBeNull();
  const viewport = page.viewportSize();
  expect(viewport).not.toBeNull();
  expect(bounds!.x, `${label}: left edge`).toBeGreaterThanOrEqual(0);
  expect(bounds!.y, `${label}: top edge`).toBeGreaterThanOrEqual(0);
  expect(bounds!.x + bounds!.width, `${label}: right edge`).toBeLessThanOrEqual(
    viewport!.width,
  );
  expect(
    bounds!.y + bounds!.height,
    `${label}: bottom edge`,
  ).toBeLessThanOrEqual(viewport!.height);
}

async function assertElementReachable(element: Locator, label: string) {
  const hitTest = await element.evaluate((button) => {
    const bounds = button.getBoundingClientRect();
    const topmost = document.elementFromPoint(
      bounds.left + bounds.width / 2,
      bounds.top + bounds.height / 2,
    );
    return {
      reachable: Boolean(
        topmost && (button === topmost || button.contains(topmost)),
      ),
      bounds: {
        x: bounds.x,
        y: bounds.y,
        width: bounds.width,
        height: bounds.height,
      },
      topmost: topmost?.outerHTML.slice(0, 160) ?? "outside viewport",
    };
  });
  expect(
    hitTest.reachable,
    `${label}: hit test ${JSON.stringify(hitTest)}`,
  ).toBe(true);
}

async function assertDialogFitsViewport(
  page: Page,
  dialog: Locator,
  label: string,
) {
  const bounds = await dialog.boundingBox();
  expect(bounds, `${label}: dialog has no box`).not.toBeNull();
  const viewport = page.viewportSize();
  expect(viewport).not.toBeNull();
  expect(bounds!.x, `${label}: left edge`).toBeGreaterThanOrEqual(0);
  expect(bounds!.y, `${label}: top edge`).toBeGreaterThanOrEqual(0);
  expect(bounds!.x + bounds!.width, `${label}: right edge`).toBeLessThanOrEqual(
    viewport!.width,
  );
  expect(
    bounds!.y + bounds!.height,
    `${label}: bottom edge`,
  ).toBeLessThanOrEqual(viewport!.height);
}
