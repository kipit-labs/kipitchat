import type { Page } from "@playwright/test";

import { SITE } from "../playwright.config";
import { expect, orchard, say, test } from "./fixtures";

/** Fails the test if page ever calls the linked site: only the server may. */
function neverCallsTheSite(page: Page) {
  page.on("request", (r) => expect(new URL(r.url()).host, `the browser called ${r.url()}`).not.toBe(SITE));
}

// Ana sends a link: Bo, in French, sees its page's title, text and picture come under it, from the server. Ana removes
// it, for both, and it doesn't come back with the page loaded again; a page with nothing to say shows nothing.
test("a link shows its page's preview", async ({ page, account: _, bo, phone }) => {
  const { id, general } = await orchard(page, bo);
  expect((await bo.request.patch("/api/me", { data: { language: "fr" } })).ok(), "French").toBeTruthy();
  for (const p of [page, bo]) {
    neverCallsTheSite(p);
    await p.goto(`/c/${id}/${general}`);
  }
  await expect(bo.getByRole("textbox", { name: "Écrire dans #general" })).toBeVisible();
  await say(page, general, `http://${SITE}/untitled`);
  const composer = page.getByRole("textbox", { name: "Message #general" });
  await composer.fill(`Before spring: http://${SITE}/roses`);
  await page.getByRole("button", { name: "Send", exact: true }).click();

  const card = bo.getByRole("group", { name: "Aperçu de 127.0.0.1" });
  await expect(card).toHaveCount(1);
  const link = card.getByRole("link", { name: "Pruning roses & other thorny jobs" });
  await expect(link).toHaveAttribute("href", `http://${SITE}/roses`);
  await expect(link).toHaveAttribute("rel", /noopener noreferrer/);
  await expect(card.getByText("When to cut, how much, and which gloves.")).toBeVisible();
  await expect.poll(() => card.locator("img").evaluate((i: HTMLImageElement) => i.naturalWidth)).toBe(192);
  await expect(card).toBeInViewport({ ratio: 1 }); // the list stays at its end as it grows
  await expect(card.getByRole("button")).toHaveCount(0); // not Bo's to remove
  if (phone) expect(await bo.evaluate(() => document.documentElement.scrollWidth <= innerWidth), "no sideways scroll").toBe(true);

  const mine = page.getByRole("group", { name: "Preview of 127.0.0.1" });
  await mine.getByRole("button", { name: "Remove the preview" }).click();
  await expect(mine).toHaveCount(0);
  await expect(page.getByRole("listitem").filter({ hasText: "Before spring" })).toBeFocused();
  await expect(card).toHaveCount(0);
  await bo.reload();
  await expect(bo.getByText("Before spring")).toBeVisible();
  await expect(card).toHaveCount(0);
});
