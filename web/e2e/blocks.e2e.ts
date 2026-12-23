import type { Page } from "@playwright/test";

import { MAIL_APP } from "../playwright.config";
import { befriend, expect, mainNav, orchard, say, signUp, test } from "./fixtures";

const notFriends = (name: string) => `You and ${name} aren't friends anymore, so you can't write to each other.`;
const folded = (page: Page) => page.getByRole("button", { name: /^Message from someone you blocked/ });
const channel = (page: Page) => page.getByRole("list", { name: "Messages in #general" });
const userId = async (page: Page): Promise<string> => (await (await page.request.get("/api/auth/state")).json()).user.id;

/** Blocks the person whose page is open. */
async function block(page: Page, name: string) {
  await page.getByRole("button", { name: "Block", exact: true }).click();
  await page.getByRole("alertdialog", { name: `Block ${name}?` }).getByRole("button", { name: "Block" }).click();
  await expect(page.getByText(`${name} is blocked`)).toBeVisible();
}

// Both have the conversation open; Ana blocks Bo from another tab. Bo reads what an unfriended person reads.
test("a block closes the conversation on both sides at once, and only its author is told why", async ({ fromKipitid }) => {
  const ana = await fromKipitid("Ana");
  const bo = await fromKipitid("Bo");
  await befriend(ana, bo);
  for (const [page, other] of [[ana, "Bo"], [bo, "Ana"]] as const) {
    await page.getByRole("list", { name: "Messages", exact: true }).getByRole("link", { name: other }).click();
    await expect(page.getByRole("textbox", { name: `Message ${other}` })).toBeVisible();
  }
  await bo.getByRole("textbox", { name: "Message Ana" }).fill("See you there");
  await bo.getByRole("button", { name: "Send", exact: true }).click();
  await expect(ana.getByRole("list", { name: "Messages with Bo" }).getByText("See you there")).toBeVisible();

  const tab = await ana.context().newPage();
  await tab.goto(`/friends/${await userId(bo)}`);
  await block(tab, "Bo");
  await expect(ana.getByText(/^You blocked Bo\./)).toBeVisible();
  await expect(bo.getByText(notFriends("Ana"))).toBeVisible();
  for (const [page, other] of [[ana, "Bo"], [bo, "Ana"]] as const) {
    await expect(page.getByRole("textbox")).toHaveCount(0);
    await expect(page.getByRole("button", { name: /^Call / })).toHaveCount(0);
    await expect(page.getByRole("list", { name: `Messages with ${other}` }).getByText("See you there")).toBeVisible();
  }
  // Bo may ask, and nothing tells them it isn't seen.
  await bo.goto(`/friends/${await userId(ana)}`);
  await bo.getByRole("button", { name: "Add friend" }).click();
  await expect(bo.getByRole("list", { name: "Sent requests" }).getByRole("link", { name: /Ana/ })).toBeVisible();
  await expect(tab.getByRole("list", { name: "Blocked people" }).getByRole("listitem").filter({ hasText: "Bo" })).toBeVisible();
  await expect(tab.getByRole("list", { name: "Friend requests" })).toHaveCount(0);

  await ana.getByRole("button", { name: "Unblock" }).click();
  await expect(ana.getByText(notFriends("Bo"))).toBeVisible();
  await expect(tab.getByRole("list", { name: "Blocked people" })).toHaveCount(0);
});

// Two accounts of this server's own: a block needs no kipitid. Ana reads the channel as Bo goes on writing in it.
test("in a community, the messages of someone blocked are folded and mark nothing unread", async ({ page, account: _, bo }) => {
  const { id, general } = await orchard(page, bo);
  await say(bo, general, "the apples are in");
  await page.goto(`/c/${id}/${general}`);
  await expect(channel(page).getByText("the apples are in")).toBeVisible();

  const tab = await page.context().newPage();
  await tab.goto(`/friends/${await userId(bo)}`);
  await block(tab, "Bo");
  await expect(folded(page)).toHaveCount(1);
  await expect(channel(page).getByText("the apples are in")).toBeHidden();
  await say(bo, general, "@Ana come and see");
  await expect(folded(page)).toHaveCount(2);
  await expect(page.getByRole("status").filter({ hasText: "come and see" })).toHaveCount(0);

  await folded(page).last().focus();
  await page.keyboard.press("Enter");
  await expect(folded(page).last()).toHaveAttribute("aria-expanded", "true");
  await expect(channel(page).getByText("come and see")).toBeVisible();
  await expect(channel(page).getByText("the apples are in")).toBeHidden();

  // Elsewhere, nothing shows as unread; what someone else writes would.
  await expect(tab.getByRole("list", { name: "Blocked people" }).getByRole("listitem").filter({ hasText: "Bo" })).toBeVisible();
  await page.goto("/");
  await say(bo, general, "@Ana hello?");
  await expect.poll(async () => (await (await page.request.get("/api/unreads")).json())[0]).toMatchObject({ unread: false, mentions: 0 });
  await expect(tab).toHaveTitle("Friends · kipitchat");

  await tab.getByRole("list", { name: "Blocked people" }).getByRole("button", { name: "Unblock" }).click();
  await expect(tab.getByRole("list", { name: "Blocked people" })).toHaveCount(0);
  await expect(tab).toHaveTitle("• Friends · kipitchat");
  await page.goto(`/c/${id}/${general}`);
  await expect(channel(page).getByText("hello?")).toBeVisible();
  await expect(folded(page)).toHaveCount(0);
});

// The server that sends email has no kipitid: no friends there, but a block works and is listed on the account page.
test("without kipitid, a member's page is there to block them", async ({ page, browser, phone }) => {
  await signUp(page, "Ana");
  const context = await browser.newContext({ baseURL: MAIL_APP });
  const bo = await context.newPage();
  await signUp(bo, "Bo");
  const { id, general } = await orchard(page, bo, MAIL_APP);
  await page.goto(`${MAIL_APP}/c/${id}/${general}`);
  if (phone) await page.getByRole("button", { name: "Members" }).click();
  await page.getByRole("list", { name: "Members" }).getByRole("link", { name: "Bo" }).click();
  await expect(page.getByRole("heading", { name: "Member", level: 1 })).toBeVisible();
  await expect(page.getByRole("button", { name: "Add friend" })).toHaveCount(0);
  await block(page, "Bo");
  await expect(page.getByRole("button", { name: "Unblock" })).toBeVisible();
  await page.goto(`${MAIL_APP}/settings`);
  await page.getByRole("list", { name: "Blocked people" }).getByRole("button", { name: "Unblock" }).click();
  await expect(page.getByRole("list", { name: "Blocked people" })).toHaveCount(0);
  await context.close();
});

test("a picture from kipitid shows by its person", async ({ fromKipitid }) => {
  const ana = await fromKipitid("Ana");
  const bo = await fromKipitid("Bo", { picture: true });
  await befriend(ana, bo);
  await bo.reload(); // their own account is read once, and the picture comes just after the first sign-in
  const src = new RegExp(`/api/social/people/${await userId(bo)}/picture\\?v=v1$`);
  const row = ana.getByRole("list", { name: "Messages", exact: true }).getByRole("link", { name: "Bo" });
  await expect(row.locator("img")).toHaveAttribute("src", src);
  await expect(mainNav(bo).getByRole("link", { name: "Settings" }).locator("img")).toHaveAttribute("src", src);
  await expect.poll(() => row.locator("img").evaluate((i: HTMLImageElement) => i.naturalWidth)).toBe(16);
});
