import { defineConfig } from "@playwright/test";
import path from "node:path";

export default defineConfig({
  testDir: "./tests",
  timeout: 180_000,
  workers: 1,
  fullyParallel: false,
  reporter: [["list"]],
  outputDir: path.resolve(__dirname, "../test-results"),
  use: {
    baseURL: "http://127.0.0.1:5051",
    channel: "chrome",
    headless: true,
    screenshot: "only-on-failure",
    trace: "retain-on-failure"
  },
  webServer: {
    command: "bash e2e/start.sh",
    cwd: path.resolve(__dirname, ".."),
    url: "http://127.0.0.1:5051/api/v1/health",
    reuseExistingServer: false,
    timeout: 120_000,
    stdout: "pipe",
    stderr: "pipe"
  }
});
