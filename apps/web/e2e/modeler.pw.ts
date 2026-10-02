import { expect, test } from "@playwright/test";
import { mkdir, readFile, rm, writeFile } from "node:fs/promises";
import { tmpdir } from "node:os";
import { resolve } from "node:path";

const apiURL = process.env.ORQFLOW_URL ?? "http://127.0.0.1:17400";
const root = resolve(import.meta.dirname, "../../..");
const evidence = resolve(root, ".orqflow/evidence");

test("modeler creates, deploys, and round-trips native and BPMN workflows", async ({
  page,
  request,
}) => {
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await mkdir(evidence, { recursive: true });
  await page.setViewportSize({ width: 1440, height: 1000 });
  await page.goto("/modeler");
  await expect(
    page.getByRole("heading", { name: "Workflow modeler" }),
  ).toBeVisible();

  const nativeName = `BrowserModeler${Date.now()}`;
  await page.getByRole("button", { name: "New workflow" }).click();
  const name = page.getByRole("textbox", { name: "Workflow name" });
  await name.fill(nativeName);
  await name.press("Enter");
  const startNode = page
    .locator(".react-flow__node")
    .filter({ hasText: "Start" })
    .first();
  await startNode.click();
  await page
    .getByRole("textbox", { name: "Title" })
    .fill("Browser acceptance entry");
  await page.getByRole("button", { name: "Validate" }).click();
  const deploy = page.getByRole("button", { name: "Deploy" });
  await expect(deploy).toBeEnabled();
  await deploy.click();
  await expect(page.getByText("Workflow deployed")).toBeVisible();

  const nativeCreate = await request.post(
    `${apiURL}/api/v1/workflows/${nativeName}/requests`,
    {
      data: { source: "modeler-browser-acceptance" },
    },
  );
  expect(nativeCreate.status(), await nativeCreate.text()).toBe(201);
  const nativeRequest = await nativeCreate.json();
  await expect
    .poll(async () => {
      const response = await request.get(
        `${apiURL}/api/v1/requests/${nativeRequest.requestId}`,
      );
      const result = await response.json();
      expect(result.incident, JSON.stringify(result.incident)).toBeFalsy();
      return result.status;
    })
    .toBe("completed");
  await page.screenshot({
    path: resolve(evidence, "modeler-native-deployed.png"),
    fullPage: true,
  });

  const source = await readFile(
    resolve(root, "examples/migration/order.bpmn"),
    "utf8",
  );
  const bpmnName = `BrowserBPMN${Date.now()}`;
  const uniqueBPMN = source.replace(
    'id="OrderFulfillment" name="Order fulfillment"',
    `id="${bpmnName}" name="Browser imported order"`,
  );
  const bpmnPath = resolve(tmpdir(), `${bpmnName}.bpmn`);
  await writeFile(bpmnPath, uniqueBPMN);
  const fileInput = page.getByLabel("Open workflow file");
  await fileInput.setInputFiles(bpmnPath);
  await expect(
    page.getByRole("textbox", { name: "Workflow name" }),
  ).toHaveValue(bpmnName);
  await expect(page.getByText("Import report")).toBeVisible();
  const deadlineNode = page
    .locator(".react-flow__node")
    .filter({ hasText: "Deadline expired" });
  await expect(deadlineNode).toContainText("Boundary event");
  await expect(
    deadlineNode
      .locator(":scope > div")
      .filter({ hasText: "Deadline expired" }),
  ).toHaveClass(/rounded-full/);
  await page
    .locator(".react-flow__node")
    .filter({ hasText: "Validate order" })
    .click();
  await page
    .getByRole("textbox", { name: "Title" })
    .fill("Validate imported order");

  const downloadPromise = page.waitForEvent("download");
  await page.getByRole("button", { name: "Export JSON" }).click();
  const download = await downloadPromise;
  const exportedPath = resolve(tmpdir(), `${bpmnName}.orq.json`);
  await download.saveAs(exportedPath);
  const exported = JSON.parse(await readFile(exportedPath, "utf8")) as {
    name: string;
    blocks: Array<Record<string, unknown>>;
    scopes?: Array<Record<string, unknown>>;
    [key: string]: unknown;
  };
  expect(exported.name).toBe(bpmnName);
  expect(
    exported.blocks.some((block) => block.title === "Validate imported order"),
  ).toBe(true);
  expect(
    exported.blocks.some((block) => typeof block.parentId === "string"),
  ).toBe(true);
  expect(exported.scopes?.length ?? 0).toBeGreaterThan(0);
  expect(exported.scopes?.[0]?.interrupts).toBeTruthy();
  const fulfillment = exported.blocks.find(
    (block) => block.id === "fulfillment",
  );
  expect(fulfillment).toBeTruthy();
  fulfillment!.vendorExtension = { retained: true, source: "browser-test" };
  const roundtripInputPath = resolve(
    tmpdir(),
    `${bpmnName}-roundtrip.orq.json`,
  );
  await writeFile(roundtripInputPath, JSON.stringify(exported, null, 2));

  await fileInput.setInputFiles(roundtripInputPath);
  await expect(
    page.getByRole("textbox", { name: "Workflow name" }),
  ).toHaveValue(bpmnName);
  const roundtripDownloadPromise = page.waitForEvent("download");
  await page.getByRole("button", { name: "Export JSON" }).click();
  const roundtripDownload = await roundtripDownloadPromise;
  const roundtripOutputPath = resolve(
    tmpdir(),
    `${bpmnName}-roundtrip-output.orq.json`,
  );
  await roundtripDownload.saveAs(roundtripOutputPath);
  const roundtripped = JSON.parse(
    await readFile(roundtripOutputPath, "utf8"),
  ) as typeof exported;
  expect(roundtripped.scopes).toEqual(exported.scopes);
  expect(
    roundtripped.blocks.find((block) => block.id === "fulfillment")
      ?.vendorExtension,
  ).toEqual({ retained: true, source: "browser-test" });
  expect(
    roundtripped.blocks.some((block) => typeof block.parentId === "string"),
  ).toBe(true);
  const invalidValidationResponse = page.waitForResponse(
    (response) =>
      response.url().endsWith("/api/v1/modeler/validate") &&
      response.request().method() === "POST",
  );
  await page.getByRole("button", { name: "Validate" }).click();
  const invalidValidation = await invalidValidationResponse;
  expect(invalidValidation.status()).toBe(400);
  expect((await invalidValidation.json()).error.message).toContain(
    'unknown field "vendorExtension"',
  );

  const deployable = structuredClone(roundtripped);
  delete deployable.blocks.find((block) => block.id === "fulfillment")
    ?.vendorExtension;
  const deployablePath = resolve(tmpdir(), `${bpmnName}-deployable.orq.json`);
  await writeFile(deployablePath, JSON.stringify(deployable, null, 2));
  await fileInput.setInputFiles(deployablePath);
  const validationResponse = page.waitForResponse(
    (response) =>
      response.url().endsWith("/api/v1/modeler/validate") &&
      response.request().method() === "POST",
  );
  await page.getByRole("button", { name: "Validate" }).click();
  const validation = await (await validationResponse).json();
  expect(validation.valid, JSON.stringify(validation)).toBe(true);
  await expect(page.getByRole("button", { name: "Deploy" })).toBeEnabled();
  await page.screenshot({
    path: resolve(evidence, "modeler-bpmn-roundtrip.png"),
    fullPage: true,
  });
  const deployedResponse = page.waitForResponse(
    (response) =>
      response.url().endsWith("/api/v1/deployments") &&
      response.request().method() === "POST",
  );
  await page.getByRole("button", { name: "Deploy" }).click();
  const deployed = await deployedResponse;
  expect(deployed.ok(), await deployed.text()).toBe(true);
  await expect(page.getByText("Workflow deployed")).toBeVisible();

  const listed = await request.get(`${apiURL}/api/v1/workflows`);
  expect(listed.ok(), await listed.text()).toBe(true);
  const workflowList = await listed.json();
  expect(JSON.stringify(workflowList)).toContain(bpmnName);
  expect(errors).toEqual([]);
  const video = page.video();
  await page.close();
  if (video) await video.saveAs(resolve(evidence, "modeler-acceptance.webm"));
  await Promise.all([
    rm(bpmnPath, { force: true }),
    rm(exportedPath, { force: true }),
    rm(roundtripInputPath, { force: true }),
    rm(roundtripOutputPath, { force: true }),
    rm(deployablePath, { force: true }),
  ]);
});
