import { resolve } from "node:path";
import { defineConfig, devices } from "@playwright/test";

const dataDir = resolve("tmp/e2e");
const workspaceRoot = resolve("tmp/e2e-ws");
const baseURL = "http://localhost:5174";

export default defineConfig({
  testDir: "frontend/tests/e2e",
  fullyParallel: true,
  forbidOnly: Boolean(process.env.CI),
  reporter: process.env.CI ? [["github"], ["html", { open: "never" }]] : "list",
  use: {
    baseURL,
    trace: "retain-on-failure",
  },
  projects: [
    { name: "chromium", use: { ...devices["Desktop Chrome"] } },
    { name: "webkit", use: { ...devices["Desktop Safari"] } },
  ],
  webServer: [
    {
      command: `go run ./cmd/hangar engine --data-dir "${dataDir}" --workspace-root "${workspaceRoot}" --allow-origin ${baseURL} --heartbeat 1s`,
      wait: { stderr: /engine listening/ },
      stderr: "pipe",
      timeout: 120_000,
    },
    {
      command: "node node_modules/vite/bin/vite.js",
      cwd: "frontend",
      url: baseURL,
      env: { HANGAR_DATA_DIR: dataDir, HANGAR_VITE_PORT: "5174" },
    },
  ],
});
