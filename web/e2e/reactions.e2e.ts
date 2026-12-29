import type { Page } from "@playwright/test";

import { befriend, expect, openActions, orchard, say, test } from "./fixtures";

const userId = async (page: Page): Promise<string> => (await (await page.request.get("/api/auth/state")).json()).user.id;
const message = (page: Page, text: string) => page.getByRole("list", { name: /^Messages (in|with)/ }).getByRole("listitem").filter({ hasText: text });
const chips = (page: Page, text: string) => message(page, text).getByRole("group", { name: "Reactions" }).getByRole("button");
const menu = (page: Page, text: string) => message(page, text).getByRole("button", { name: /^Actions on / });

// Bo reacts from the menu and Ana sees it come; a tap adds hers, another takes it back. Everyone who did is listed.
test("a reaction shows live to everyone, with who made it", async ({ page, account: _, bo }) => {
  const { id, general } = await orchard(page, bo);
  await say(page, general, "the plums are ripe");
  for (const p of [page, bo]) await p.goto(`/c/${id}/${general}`);

  await openActions(menu(bo, "plums"));
  await bo.getByRole("menuitem", { name: "React with 🎉" }).click();
  await expect(chips(bo, "plums")).toHaveAccessibleName("🎉 from you");
  await expect(chips(bo, "plums")).toHaveAttribute("aria-pressed", "true");
  await expect(chips(page, "plums")).toHaveAccessibleName("🎉 from Bo");
  await expect(chips(page, "plums")).toHaveAttribute("aria-pressed", "false");

  await chips(page, "plums").click();
  await expect(chips(page, "plums")).toHaveAccessibleName("🎉 from Bo and you");
  await expect(chips(bo, "plums")).toHaveAccessibleName("🎉 from you and Ana");
  await expect(chips(bo, "plums")).toHaveText("🎉2");

  await page.reload();
  await openActions(menu(page, "plums"));
  await page.getByRole("menuitem", { name: "See who reacted" }).click();
  const who = page.getByRole("dialog", { name: "Reactions" });
  await expect(who.getByRole("list", { name: "🎉" }).getByRole("listitem")).toHaveText(["Bo", "Ana"]);
  await page.keyboard.press("Escape");
  await expect(message(page, "plums")).toBeFocused();

  await chips(page, "plums").click();
  await expect(chips(bo, "plums")).toHaveAccessibleName("🎉 from you");
  await chips(bo, "plums").click();
  await expect(chips(page, "plums")).toHaveCount(0);
  await expect(chips(bo, "plums")).toHaveCount(0);
  await expect(message(bo, "plums")).toBeFocused(); // its button went
});

test("reacting takes only the keyboard", async ({ page, account: _, bo }) => {
  const { id, general } = await orchard(page, bo);
  await say(bo, general, "the plums are ripe");
  await page.goto(`/c/${id}/${general}`);
  await menu(page, "plums").focus();
  await page.keyboard.press("Enter");
  await expect(page.getByRole("menuitem", { name: "React with 👍" })).toBeFocused();
  await page.keyboard.press("ArrowRight");
  await expect(page.getByRole("menuitem", { name: "React with ❤️" })).toBeFocused();
  await page.keyboard.press("Enter");
  await expect(chips(page, "plums")).toHaveAccessibleName("❤️ from you");
  await chips(page, "plums").focus();
  await page.keyboard.press("Enter");
  await expect(chips(page, "plums")).toHaveCount(0);
});

test("the reactions of someone you blocked aren't shown to you", async ({ page, account: _, bo }) => {
  const { id, general } = await orchard(page, bo);
  await say(page, general, "the plums are ripe");
  await page.goto(`/c/${id}/${general}`);
  await openActions(menu(page, "plums"));
  await page.getByRole("menuitem", { name: "React with 👍" }).click();
  await bo.goto(`/c/${id}/${general}`);
  await chips(bo, "plums").click();
  await expect(chips(page, "plums")).toHaveText("👍2");
  expect((await page.request.put(`/api/social/blocks/${await userId(bo)}`)).ok()).toBeTruthy();
  await page.reload();
  await expect(chips(page, "plums")).toHaveText("👍1");
  await expect(chips(bo, "plums")).toHaveText("👍2"); // Bo isn't told
});

test("once friends no more, no one reacts, and each may take theirs back", async ({ fromKipitid }) => {
  const ana = await fromKipitid("Ana");
  const bo = await fromKipitid("Bo");
  await befriend(ana, bo);
  const { channel_id } = await (await ana.request.put(`/api/directs/${await userId(bo)}`)).json();
  await say(ana, channel_id, "the plums are ripe");
  for (const p of [ana, bo]) await p.goto(`/d/${channel_id}`);
  await openActions(menu(bo, "plums"));
  await bo.getByRole("menuitem", { name: "React with 👍" }).click();
  await expect(chips(ana, "plums")).toBeEnabled();
  expect((await ana.request.delete(`/api/social/friends/${await userId(bo)}`)).ok()).toBeTruthy();
  await expect(chips(ana, "plums")).toBeDisabled();
  await expect(bo.getByRole("textbox")).toHaveCount(0);
  await chips(bo, "plums").click();
  await expect(chips(ana, "plums")).toHaveCount(0);
});
