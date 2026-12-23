import type { Page } from "@playwright/test";

import { MAIL_APP } from "../playwright.config";
import { address, expect, home, linkMailedTo, openSettings, PASSWORD, signUp, test } from "./fixtures";

async function changeTo(page: Page, email: string) {
  await page.getByRole("button", { name: "Change email" }).click();
  const dialog = page.getByRole("dialog", { name: "Change email" });
  await dialog.getByLabel("New email").fill(email);
  await dialog.getByLabel("Password").fill(PASSWORD);
  await dialog.getByRole("button", { name: "Change email" }).click();
}

// The new address gets a link; opened signed out, it asks for the sign-in (still the old address), then makes the change.
test("changes the email once the link sent to the new one is opened", async ({ page }) => {
  const email = await signUp(page, "Di");
  const next = address();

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
