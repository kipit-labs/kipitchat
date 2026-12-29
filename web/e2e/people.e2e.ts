import type { Page } from "@playwright/test";

import { befriend, expect, orchard, say, test } from "./fixtures";

const card = (page: Page, name: string) => page.getByRole("dialog", { name, exact: true });
const messages = (page: Page) => page.getByRole("list", { name: "Messages in #general" });

// A person's card opens where you are, from the members, an author's name or picture, and a mention; closed, the focus
// goes back. Your own name, a name nobody or two members have, and @everyone lead nowhere.
test("a person's card opens over the channel", async ({ page, account: _, bo, phone }) => {
  const { id, general } = await orchard(page, bo);
  await say(bo, general, "the apples are in");
  await say(page, general, "well done @bo, @Ana and @Cy");
  await page.goto(`/c/${id}/${general}`);
  const address = page.url();

  const author = messages(page).getByRole("button", { name: "Bo", exact: true });
  await author.click();
  await expect(card(page, "Bo").getByText("Member")).toBeVisible();
  await expect(card(page, "Bo").getByRole("button", { name: "Add friend" })).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(card(page, "Bo")).toHaveCount(0);
  await expect(author).toBeFocused();
  // The picture is the name's twin, for the pointer alone.
  await messages(page).getByRole("listitem").filter({ hasText: "the apples" }).locator("button[aria-hidden]").click();
  await expect(card(page, "Bo")).toBeVisible();
  await page.keyboard.press("Escape");

  await messages(page).getByRole("button", { name: "@bo", exact: true }).click();
  await expect(card(page, "Bo")).toBeVisible();
  await page.keyboard.press("Escape");
  for (const name of ["Ana", "@Ana", "@Cy"]) await expect(messages(page).getByRole("button", { name, exact: true })).toHaveCount(0);

  if (phone) await page.getByRole("button", { name: "Members" }).click();
  const members = page.getByRole("list", { name: "Members" });
  await expect(members.getByRole("button", { name: /Ana/ })).toHaveCount(0);
  const row = members.getByRole("button", { name: /^Bo/ });
  await row.click();
  await card(page, "Bo").getByRole("button", { name: "Block", exact: true }).click();
  await page.getByRole("alertdialog", { name: "Block Bo?" }).getByRole("button", { name: "Block" }).click();
  await expect(card(page, "Bo").getByRole("button", { name: "Unblock" })).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(row).toBeFocused();
  if (phone) await page.keyboard.press("Escape");
  await expect(messages(page).getByRole("button", { name: /^Message from someone you blocked/ })).toBeVisible();
  expect(page.url()).toBe(address);
});

// From the card: ask to be friends, and once friends, write.
test("a person's card leads to friendship and to the conversation", async ({ fromKipitid }) => {
  const ana = await fromKipitid("Ana");
  const bo = await fromKipitid("Bo");
  const { id, general } = await orchard(ana, bo);
  await say(bo, general, "the apples are in");
  await ana.goto(`/c/${id}/${general}`);
  await messages(ana).getByRole("button", { name: "Bo", exact: true }).click();
  await expect(card(ana, "Bo").getByRole("link", { name: "Message" })).toHaveCount(0);
  await card(ana, "Bo").getByRole("button", { name: "Add friend" }).click();
  await expect(card(ana, "Bo").getByRole("button", { name: "Add friend" })).toHaveCount(0);
  await befriend(ana, bo);
  await card(ana, "Bo").getByRole("link", { name: "Message" }).click();
  await expect(ana).toHaveURL(/\/d\/\w{26}$/);
  await expect(ana.getByRole("heading", { name: "Bo", level: 2 })).toBeVisible();

  // In a conversation too.
  const { pathname } = new URL(ana.url());
  await say(ana, pathname.split("/")[2], "Hello");
  await bo.goto(pathname);
  await bo.getByRole("list", { name: "Messages with Ana" }).getByRole("button", { name: "Ana", exact: true }).click();
  await expect(card(bo, "Ana").getByRole("button", { name: "Unfriend" })).toBeVisible();
});
