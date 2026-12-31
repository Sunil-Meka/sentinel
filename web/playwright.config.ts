import { defineConfig } from "@playwright/test"
const port = 17649
const baseURL = "http://127.0.0.1:" + port
export default defineConfig({
  testDir: "./tests",
  timeout: 45000,
  expect: { timeout: 10000 },
  workers: 1,
  use: {
    baseURL,
    channel: process.env.CHROME_CHANNEL || undefined,
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
    viewport: { width: 1360, height: 900 },
  },
  reporter: "list",
  webServer: {
    command: `../.sentinel/bin/sentinel -port ${port} -data ../.sentinel/test-${process.pid}`,
    url: baseURL + "/api/status",
    reuseExistingServer: false,
    timeout: 20000,
  },
})
