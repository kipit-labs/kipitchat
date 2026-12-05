import type { Page } from "@playwright/test";

import { expect, home, test } from "./fixtures";

const card = (page: Page) => page.getByRole("region", { name: "Install kipitchat" });

/** What Chrome fires when the app can be installed, faked: it records the prompt, and the user accepts. */
async function offerInstall(page: Page) {
  await page.evaluate(() => {
    const e = new Event("beforeinstallprompt", { cancelable: true });
    Object.assign(e, {
      prompt: async () => void ((window as unknown as { prompted?: boolean }).prompted = true),
      userChoice: Promise.resolve({ outcome: "accepted" }),
    });
    window.dispatchEvent(e);
  });
}

// Chrome and Android hold their install prompt for the card's button; iPhones can't be prompted, so the card says
// where Safari keeps it.
test("the home screen offers to install the app", async ({ page, account: _, phone }) => {
  await expect(home(page)).toBeVisible();
  if (phone) {
    await expect(card(page)).toContainText("In Safari, tap Share, then Add to Home Screen.");
    await expect(card(page).getByRole("button", { name: "Install" })).toBeHidden();
    return;
  }
  await expect(card(page)).toBeHidden();
  await offerInstall(page);
  await card(page).getByRole("button", { name: "Install" }).click();
  await expect(card(page)).toBeHidden();
  expect(await page.evaluate(() => (window as unknown as { prompted?: boolean }).prompted)).toBe(true);
});

// Hidden once is hidden for good on this device: not back on the next visit.
test("the install card stays dismissed", async ({ page, account: _, phone }) => {
  await expect(home(page)).toBeVisible();
  if (!phone) await offerInstall(page);
  await card(page).getByRole("button", { name: "Hide" }).click();
  await expect(card(page)).toBeHidden();
  await page.reload();
  await expect(home(page)).toBeVisible();
  if (!phone) await offerInstall(page);
  await expect(card(page)).toBeHidden();
});
