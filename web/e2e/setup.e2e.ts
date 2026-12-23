import { mkdir, writeFile } from "node:fs/promises";
import { expect, test } from "@playwright/test";

import { SETUP_TOKEN } from "../playwright.config";
import { ADMIN, ADMIN_STATE, home, mainNav, offline, PASSWORD } from "./fixtures";
import { totp } from "./totp";

// The run's fresh database has no account: the setup page makes the admin with the setup token from the server's
// logs. Its session, with the authenticator app admin pages need, is kept for the tests' invites (fixtures.ts adminAPI).
test("the first admin sets the instance up with the setup token", async ({ page, context }) => {
  await offline(context);
  await page.goto("/");
  await expect(page.getByRole("heading", { name: "Create the admin account" })).toBeVisible();
  await page.getByLabel("Setup token").fill("not the token");
  await page.getByLabel("Name").fill("Admin");
  await page.getByLabel("Email").fill(ADMIN);
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Create admin account" }).click();
  await expect(page.getByRole("alert")).toBeVisible();

  await page.getByLabel("Setup token").fill(SETUP_TOKEN);
  await page.getByRole("button", { name: "Create admin account" }).click();
  await expect(home(page)).toBeVisible();
  // The admin pages need a second factor first.
  await mainNav(page).getByRole("link", { name: "Admin" }).click();
  await expect(page.getByRole("heading", { name: "Admins need a second factor" })).toBeVisible();
  const { secret } = await (await page.request.post("/api/me/totp", { data: { password: PASSWORD } })).json();
  expect((await page.request.put("/api/me/totp", { data: { code: totp(secret) } })).ok()).toBe(true);
  await page.reload();
  await expect(page.getByRole("heading", { name: "People", level: 1 })).toBeVisible();
  await mainNav(page).getByRole("link", { name: "Messages" }).click();
  await expect(home(page)).toBeVisible();
  await mkdir("e2e-auth", { recursive: true });
  await context.storageState({ path: ADMIN_STATE });
  await writeFile(`${ADMIN_STATE}.secret`, secret);
});
