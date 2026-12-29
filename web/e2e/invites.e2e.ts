import type { Page } from "@playwright/test";

import { befriend, expect, home, mainNav, orchard, PASSWORD, test } from "./fixtures";

const post = async (who: Page, path: string, data: object) => (await (await who.request.post(path, { data })).json()) as { id: string; code: string };
const people = (page: Page) => page.getByRole("dialog", { name: "Invite people" });
/** The link the open dialog gives. */
const link = async (page: Page) => (await people(page).getByText(/\/i\/\w+$/).textContent())!;

// Just made, a community offers to invite, in its header and in its empty channel: a link ready to copy, the same one
// each time. A member who isn't an admin has neither.
test("whoever may invites people from the community itself", async ({ page, account: _, bo, phone }) => {
  await mainNav(page).getByRole("button", { name: "Create a community" }).click();
  const make = page.getByRole("dialog", { name: "Create a community" });
  await make.getByLabel("Name").fill("Book club");
  await make.getByRole("button", { name: "Create" }).click();
  await expect(page.getByRole("heading", { name: "Book club", level: 1 })).toBeVisible();
  const header = page.getByRole("region", { name: "Book club" }).getByRole("button", { name: "Invite people" });
  await header.click();
  const first = await link(page);
  await expect(people(page).getByText(/^Works until /)).toBeVisible();
  await expect(people(page).getByRole("button", { name: "Copy link" })).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(header).toBeFocused();

  if (phone) await page.getByRole("link", { name: "general" }).click();
  const channel = page.getByRole("region", { name: "general" });
  await expect(channel.getByText("No messages yet")).toBeVisible();
  await channel.getByRole("button", { name: "Invite people" }).click();
  expect(await link(page), "the link it has already").toBe(first);
  await people(page).getByRole("link", { name: "Other links and limits" }).click();
  await expect(page.getByRole("list", { name: "Invite links" }).getByRole("listitem")).toHaveCount(1);

  await bo.goto(new URL(first).pathname);
  await bo.getByRole("button", { name: "Join community" }).click();
  await expect(bo.getByRole("heading", { name: "Book club", level: 1 })).toBeVisible();
  if (phone) await bo.getByRole("link", { name: "general" }).click();
  await expect(bo.getByText("No messages yet")).toBeVisible();
  await expect(bo.getByRole("button", { name: "Invite people", includeHidden: true })).toHaveCount(0);
  // No longer new, its empty channel only waits for a message; the header still invites.
  await page.goto(new URL(page.url()).pathname.replace(/settings$/, ""));
  await expect(header).toBeVisible();
  if (phone) await page.getByRole("link", { name: "general" }).click();
  await expect(channel.getByText("No messages yet")).toBeVisible();
  await expect(channel.getByRole("button", { name: "Invite people" })).toHaveCount(0);
});

// Signed out, the link says what it leads to, then leads to the sign-in and back. One that stopped working says so,
// signed in or not, with a way out; one to a community you are in opens it.
test("an invite link says what it leads to", async ({ page, account, bo }) => {
  const { id } = await orchard(bo, page);
  const { code } = await post(bo, `/api/communities/${id}/invites`, {});
  await page.goto(`/i/${code}`);
  await expect(page.getByText("You're already in it")).toBeVisible();
  await expect(page.getByRole("button", { name: "Join community" })).toHaveCount(0);
  await page.getByRole("link", { name: "Open Orchard" }).click();
  await expect(page.getByRole("heading", { name: "Orchard", level: 1 })).toBeFocused();

  await page.goto("/i/nope");
  await expect(page.getByText("This invite doesn't work")).toBeVisible();
  await page.getByRole("main").getByRole("link", { name: "Messages" }).click();
  await expect(home(page)).toBeFocused();

  const { id: other } = await post(bo, "/api/communities", { name: "Go club" });
  const { code: go } = await post(bo, `/api/communities/${other}/invites`, {});
  await page.context().clearCookies();
  await page.goto("/i/nope");
  await expect(page.getByRole("heading", { name: "This invite doesn't work", level: 1 })).toBeVisible();
  await expect(page.getByRole("button", { name: "Sign in" })).toBeVisible();
  await page.goto(`/i/${go}`);
  await expect(page.getByRole("heading", { name: "Go club", level: 1 })).toBeVisible();
  await expect(page.getByText("You're invited to join this community on kipitchat.")).toBeVisible();
  await expect(page.getByText("1 member")).toBeVisible();
  await page.getByRole("button", { name: "Sign in to join" }).click();
  await page.getByLabel("Email").fill(account.email);
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await page.getByRole("button", { name: "Join community" }).click();
  await expect(page.getByRole("heading", { name: "Go club", level: 1 })).toBeFocused();
});

// With no friend and no community, home says how to start; with either, it is as before.
test("home says how to start", async ({ fromKipitid }) => {
  const ana = await fromKipitid("Ana");
  await expect(ana.getByText("Welcome to kipitchat").filter({ visible: true }).first()).toBeVisible();
  await expect(ana.getByText(/invite link/).filter({ visible: true })).toBeVisible();
  await expect(ana.getByRole("link", { name: "Add a friend" })).toBeVisible();
  await expect(ana.getByRole("main").getByRole("button", { name: "Create a community" })).toBeVisible();
  await expect(ana.getByText("No one to write to yet")).toHaveCount(0);

  await post(ana, "/api/communities", { name: "Orchard" });
  await ana.reload();
  await expect(ana.getByText("No one to write to yet")).toBeVisible();
  await expect(ana.getByText("Welcome to kipitchat")).toHaveCount(0);
  await befriend(ana, await fromKipitid("Bo"));
  await expect(ana.getByRole("list", { name: "Messages", exact: true }).getByRole("link", { name: "Bo" })).toBeVisible();
});
