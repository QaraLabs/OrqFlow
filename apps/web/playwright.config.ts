import { defineConfig } from "@playwright/test";

export default defineConfig({
  testDir: "./e2e",
  testMatch: "**/*.pw.ts",
  outputDir: "../../.orqflow/playwright",
  fullyParallel: false,
  workers: 1,
  timeout: 60_000,
  expect: { timeout: 15_000 },
  use: {
    baseURL: process.env.ORQFLOW_WEB_URL ?? "http://127.0.0.1:5173",
    viewport: { width: 1440, height: 1000 },
    colorScheme: "light",
    launchOptions: { executablePath: process.env.CHROMIUM_EXECUTABLE_PATH },
    video: { mode: "on", size: { width: 1440, height: 1000 } },
    trace: "retain-on-failure",
  },
});
