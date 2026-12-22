import { readFile } from "node:fs/promises";
import type { Page } from "@playwright/test";

import { MAIL_APP, MAILBOX, SETUP_TOKEN } from "../playwright.config";
import { ADMIN, expect, home, openSettings, PASSWORD, test } from "./fixtures";

const address = () => `e2e-${crypto.randomUUID()}@e2e.test`;

/** The page of the link in the last email to address, once one has come. */
async function linkMailedTo(address: string): Promise<string> {
  // The text is quoted-printable: long lines are cut by "=", and "=" itself is "=3D".
  const text = (raw: string) => raw.replace(/=\n/g, "").replaceAll("=3D", "=");
  const link = () => readFile(`${MAILBOX}/${address}`, "utf8").then((m) => /https?:\/\/\S+/.exec(text(m))?.[0] ?? "", () => "");
  await expect.poll(link, { message: `an email to ${address}` }).not.toBe("");
  const url = new URL(await link());
  return MAIL_APP + url.pathname + url.hash;
}

async function changeTo(page: Page, email: string) {
  await page.getByRole("button", { name: "Change email" }).click();
  const dialog = page.getByRole("dialog", { name: "Change email" });
  await dialog.getByLabel("New email").fill(email);
  await dialog.getByLabel("Password").fill(PASSWORD);
  await dialog.getByRole("button", { name: "Change email" }).click();
}

// The new address gets a link; opened signed out, it asks for the sign-in (still the old address), then makes the change.
test("changes the email once the link sent to the new one is opened", async ({ page }) => {
  const [email, next] = [address(), address()];
  // Its server's admin, made by whichever project comes first.
  const setup = await page.request.post(`${MAIL_APP}/api/auth/setup`, {
    data: { setupToken: SETUP_TOKEN, email: ADMIN, name: "Admin", password: PASSWORD },
  });
  expect([201, 400]).toContain(setup.status());
  await page.context().clearCookies();
  const signUp = await page.request.post(`${MAIL_APP}/api/auth/register`, { data: { email, name: "Di", password: PASSWORD } });
  expect(signUp.status()).toBe(202);
  await page.goto(await linkMailedTo(email));
  await page.getByRole("button", { name: "Confirm and sign in" }).click();
  await expect(home(page)).toBeVisible();

  await openSettings(page);
  await changeTo(page, next);
  await expect(page.getByText(`A link is on its way to ${next}.`)).toBeVisible();
  await expect(page.getByRole("main").getByText(email)).toBeVisible();

  await page.context().clearCookies();
  await page.goto(await linkMailedTo(next));
  await page.getByLabel("Email").fill(email);
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Confirm your new email" })).toBeVisible();
  await page.getByRole("button", { name: "Use this email" }).click();
  await expect(home(page)).toBeVisible();
  // By its address: the toast covers the rail's link on a phone, and stays while the pointer is on it.
  await page.goto(`${MAIL_APP}/settings`);
  await expect(page.getByRole("main").getByText(next)).toBeVisible();
});

test("changes it at once on a server sending no email", async ({ page, account: _ }) => {
  const next = address();
  await openSettings(page);
  await changeTo(page, next);
  await expect(page.getByText("Email changed.")).toBeVisible();
  await expect(page.getByRole("main").getByText(next)).toBeVisible();
});
