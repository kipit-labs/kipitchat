import { type Page } from "@playwright/test";

import { befriend, expect, home, mainNav, test } from "./fixtures";

const list = (page: Page) => page.getByRole("list", { name: "Messages", exact: true });
const log = (page: Page, name: string) => page.getByRole("list", { name: `Messages with ${name}` });

async function write(page: Page, to: string, text: string) {
  await page.getByRole("textbox", { name: `Message ${to}` }).fill(text);
  await page.getByRole("button", { name: "Send", exact: true }).click();
}

test("two friends write to each other from the home page, until they part", async ({ fromKipitid, phone }) => {
  const ana = await fromKipitid("Ana");
  const bo = await fromKipitid("Bo");
  await expect(ana.getByText("No one to write to yet")).toBeVisible();
  await expect(ana.getByRole("link", { name: "Add a friend" })).toBeVisible();
  await befriend(ana, bo);

  // The friend shows at once, with nothing written.
  await list(ana).getByRole("link", { name: "Bo" }).click();
  await expect(ana).toHaveURL(/\/d\/\w{26}$/);
  await expect(ana.getByRole("heading", { name: "Bo", level: 2 })).toBeVisible();
  await expect(ana).toHaveTitle("Bo · kipitchat");
  await expect(ana.getByText("Say the first thing to Bo.")).toBeVisible();
  await write(ana, "Bo", "Are the **plums** ripe?");
  await expect(log(ana, "Bo").getByText("Are the plums ripe?")).toBeVisible();
  await write(ana, "Bo", "Hello?");

  // Bo, on the home page, is told: on the rail and in the list.
  await expect(mainNav(bo).getByRole("link", { name: "Messages, 2 unread messages" })).toBeVisible();
  await list(bo).getByRole("link", { name: "Ana, 2 unread messages" }).click();
  await expect(log(bo, "Ana").getByText("Are the plums ripe?")).toBeVisible();
  await write(bo, "Ana", "Not yet");
  await expect(log(ana, "Bo").getByText("Not yet")).toBeVisible();
  if (phone) {
    await expect(mainNav(bo)).toBeHidden();
    await bo.getByRole("link", { name: "Back to your messages" }).click();
    await expect(home(bo)).toBeFocused();
  }
  await expect(list(bo).getByRole("link", { name: "Ana", exact: true })).toBeVisible();
  await expect(mainNav(bo).getByRole("link", { name: "Messages", exact: true })).toHaveAttribute("aria-current", "page");

  // Friends no more: what was written stays, and nothing more is.
  await bo.getByRole("link", { name: "Friends" }).click();
  await bo.getByRole("button", { name: "Unfriend" }).click();
  await bo.getByRole("alertdialog").getByRole("button", { name: "Unfriend" }).click();
  await expect(ana.getByText("You and Bo aren't friends anymore, so you can't write to each other.")).toBeVisible();
  await expect(ana.getByRole("textbox", { name: "Message Bo" })).toHaveCount(0);
  await expect(log(ana, "Bo").getByText("Not yet")).toBeVisible();
  // One's own can still go; there is nothing to do with the other's.
  await expect(ana.getByRole("button", { name: /^Actions on Bo's message/ })).toHaveCount(0);
  await ana.getByRole("button", { name: /^Actions on Ana's message.*Hello\?/ }).click();
  await expect(ana.getByRole("menuitem")).toHaveText(["Delete"]);
  await ana.getByRole("menuitem", { name: "Delete" }).click();
  await ana.getByRole("alertdialog").getByRole("button", { name: "Delete" }).click();
  await expect(log(ana, "Bo").getByText("Hello?")).toHaveCount(0);
});

test("a friend's page leads to the conversation, which can be muted", async ({ fromKipitid }) => {
  const ana = await fromKipitid("Ana");
  const bo = await fromKipitid("Bo");
  await befriend(ana, bo);
  await ana.getByRole("link", { name: "Friends" }).click();
  await ana.getByRole("list", { name: "1 friend" }).getByRole("link", { name: /Bo/ }).click();
  await ana.getByRole("link", { name: "Message", exact: true }).click();
  await expect(ana.getByRole("heading", { name: "Bo", level: 2 })).toBeVisible();
  const bell = ana.getByRole("button", { name: "Notifications for Bo" });
  await bell.click();
  await expect(ana.getByRole("menuitemradio", { name: "All messages" })).toBeChecked();
  const saved = ana.waitForResponse((r) => r.url().endsWith("/notify") && r.ok()); // a reload before it would cancel it
  await ana.getByRole("menuitemradio", { name: "Nothing" }).click();
  await saved;
  await ana.reload();
  await bell.click();
  await expect(ana.getByRole("menuitemradio", { name: "Nothing" })).toBeChecked();
});

test("a conversation that isn't yours isn't found, and someone who isn't a friend shows to be added", async ({ fromKipitid }) => {
  const ana = await fromKipitid("Ana");
  const bo = await fromKipitid("Bo");
  const cy = await fromKipitid("Cy");
  await befriend(ana, bo);
  await list(ana).getByRole("link", { name: "Bo" }).click();
  await expect(ana.getByRole("heading", { name: "Bo", level: 2 })).toBeVisible();
  await cy.goto(ana.url());
  await expect(cy.getByRole("heading", { name: "Conversation not found" })).toBeVisible();
  const { user } = await (await ana.request.get("/api/auth/state")).json();
  await cy.goto(`/d/with/${user.id}`);
  await expect(cy).toHaveURL(`/friends/${user.id}`);
  await expect(cy.getByRole("button", { name: "Add friend" })).toBeVisible();
});
