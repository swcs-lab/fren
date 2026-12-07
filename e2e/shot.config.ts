import { defineConfig } from "@playwright/test";
import path from "node:path";

export default defineConfig({
  testDir: path.resolve(__dirname, "../.tmp-shots"),
  timeout: 120_000,
  workers: 1,
  reporter: [["list"]],
  use: { baseURL: "http://127.0.0.1:5052", channel: "chrome", headless: true },
  webServer: {
    command: "PORT=5052 JWT_SECRET=shot-secret ./bin/sawangfr",
    cwd: path.resolve(__dirname, ".."),
    url: "http://127.0.0.1:5052/api/v1/health",
    reuseExistingServer: false,
    timeout: 60_000
  }
});
