import { defineConfig, devices } from "@playwright/test";

const port = Number(process.env.E2E_PORT ?? 8097) + 50;

// The website's demo as published (make demo, pnpm pages), its server in the browser: `make e2e-demo`.
export default defineConfig({
  testDir: "e2e",
  testMatch: "demo.pw.ts",
  forbidOnly: !!process.env.CI,
  retries: 0,
  reporter: "list",
  use: { baseURL: `http://localhost:${port}/kipitchat/demo/`, trace: "retain-on-failure" },
  projects: [
    { name: "iphone", use: { ...devices["iPhone 13"] } },
    { name: "desktop", use: { ...devices["Desktop Chrome"] } },
    { name: "firefox", use: { ...devices["Desktop Firefox"] } },
  ],
  webServer: {
    command: `exec node_modules/.bin/vite preview --config vite.demo.config.ts --port ${port} --strictPort`,
    url: `http://localhost:${port}/kipitchat/demo/`,
    reuseExistingServer: false,
  },
});
