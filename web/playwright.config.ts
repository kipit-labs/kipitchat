import { defineConfig, devices } from "@playwright/test";

// E2E_PORT moves the servers when 8097 is taken (another checkout running its tests); the sign-in, GIF, linked site and mail ones follow. Not
// kipitfit's (8092), kipitrek's (8091) nor kipitid's (8093), whose suites may run at the same time.
const port = Number(process.env.E2E_PORT ?? 8097);
export const OIDC_PORT = port - 5400;
const GIF_PORT = port - 5300;
/** A site to link to (e2e/site.mjs), at the one local address the server may read. */
export const SITE = `127.0.0.1:${port - 5200}`;
export const SETUP_TOKEN = "e2e-setup-token";
/** A second kipitchat, sending email (to e2e/mail.mjs, which keeps it in MAILBOX), for what goes by a mailed link. */
export const MAIL_APP = `http://localhost:${OIDC_PORT + 1}`;
const SMTP_PORT = OIDC_PORT + 2;
export const MAILBOX = "e2e-mailbox";

// UI tests drive the real app (Go binary, embedded build, SQLite) in a real browser: WebKit at phone size, as on the
// iPhone, and Chromium at desktop size. Run them with `make e2e`, which builds bin/kipitchat first. Each run starts the
// server on a fresh database; the setup project makes its admin through the setup page first.
export default defineConfig({
  testDir: "e2e",
  testMatch: "*.e2e.ts",
  fullyParallel: true,
  forbidOnly: !!process.env.CI,
  // Playwright takes half the cores: on 16, 8 workers took over 8 GB of RAM and were slower than 4.
  workers: process.env.CI ? undefined : 4,
  retries: 0, // a flaky test is a bug to fix, not to retry
  reporter: process.env.CI ? [["list"], ["html", { open: "never" }]] : "list",
  use: {
    baseURL: `http://localhost:${port}`,
    trace: "retain-on-failure",
  },
  projects: [
    { name: "setup", testMatch: "setup.e2e.ts", use: { ...devices["Desktop Chrome"] } },
    { name: "iphone", testIgnore: "setup.e2e.ts", dependencies: ["setup"], use: { ...devices["iPhone 13"] } },
    {
      name: "desktop",
      testIgnore: "setup.e2e.ts",
      dependencies: ["setup"],
      use: {
        ...devices["Desktop Chrome"],
        // A fake microphone (a beep), granted without a prompt: voice calls on Chromium. WebKit has no fake devices.
        launchOptions: { args: ["--use-fake-device-for-media-stream", "--use-fake-ui-for-media-stream"] },
      },
    },
  ],
  webServer: [
    // A fake kipitid (e2e/oidc.mjs) to sign in at, next to passwords.
    { command: `exec node e2e/oidc.mjs ${OIDC_PORT} http://localhost:${port}`, port: OIDC_PORT, reuseExistingServer: false },
    // A fake KLIPY (e2e/gifs.mjs) for the GIF picker: the server proxies it, browsers never reach it.
    { command: `exec node e2e/gifs.mjs ${GIF_PORT}`, port: GIF_PORT, reuseExistingServer: false },
    { command: `exec node e2e/site.mjs ${port - 5200}`, port: port - 5200, reuseExistingServer: false },
    {
      command: "rm -rf e2e-data && exec ../bin/kipitchat",
      url: `http://localhost:${port}/api/health`,
      reuseExistingServer: false,
      timeout: 120_000,
      env: {
        KIPITCHAT_ADDR: `:${port}`,
        // The voice port, UDP and TCP, beside the app's; the browsers reach it on the loopback.
        KIPITCHAT_VOICE_PORT: String(port + 100),
        KIPITCHAT_PUBLIC_IP: "127.0.0.1",
        KIPITCHAT_DATA_DIR: "e2e-data",
        KIPITCHAT_APP_URL: `http://localhost:${port}`,
        KIPITCHAT_SETUP_TOKEN: SETUP_TOKEN,
        KIPITCHAT_OIDC_ISSUER: `http://localhost:${OIDC_PORT}`,
        KIPITCHAT_OIDC_CLIENT_ID: "kipitchat",
        KIPITCHAT_OIDC_CLIENT_SECRET: "e2e-oidc-secret-0123456789abcdef",
        // Turns on authenticator apps (TOTP), which admins need for the admin pages.
        KIPITCHAT_SECRET_KEY: "e2e-secret-key-0123456789abcdef0123456789",
        KIPITCHAT_GIF_API_KEY: "e2e-gif-key",
        KIPITCHAT_GIF_API_URL: `http://localhost:${GIF_PORT}`,
        KIPITCHAT_LINK_PREVIEWS: "true",
        KIPITCHAT_LINK_PREVIEW_TEST_ADDR: SITE,
        // Each test's browsers send an address of their own (e2e/fixtures.ts).
        KIPITCHAT_REAL_IP_HEADER: "X-Real-IP",
        KIPITCHAT_TRUSTED_PROXIES: "127.0.0.1,::1",
      },
    },
    { command: `exec node e2e/mail.mjs ${SMTP_PORT} ${MAILBOX}`, port: SMTP_PORT, reuseExistingServer: false },
    {
      command: "rm -rf e2e-mail-data && exec ../bin/kipitchat",
      url: `${MAIL_APP}/api/health`,
      reuseExistingServer: false,
      timeout: 120_000,
      env: {
        KIPITCHAT_ADDR: `:${OIDC_PORT + 1}`,
        KIPITCHAT_VOICE_PORT: String(port + 101),
        KIPITCHAT_PUBLIC_IP: "127.0.0.1",
        KIPITCHAT_DATA_DIR: "e2e-mail-data",
        KIPITCHAT_APP_URL: MAIL_APP,
        KIPITCHAT_SETUP_TOKEN: SETUP_TOKEN,
        KIPITCHAT_REGISTRATION_ENABLED: "true",
        KIPITCHAT_REAL_IP_HEADER: "X-Real-IP",
        KIPITCHAT_TRUSTED_PROXIES: "127.0.0.1,::1",
        KIPITCHAT_SMTP_HOST: "127.0.0.1",
        KIPITCHAT_SMTP_PORT: String(SMTP_PORT),
        KIPITCHAT_SMTP_SECURITY: "none",
        KIPITCHAT_SMTP_FROM: "kipitchat@e2e.test",
      },
    },
  ],
});
