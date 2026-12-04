import type { Page } from "@playwright/test";

import { expect, home, mainNav, PASSWORD, test } from "./fixtures";

/** Creates a community from the rail and lands in it. */
async function createCommunity(page: Page, name: string) {
  await mainNav(page).getByRole("button", { name: "Create a community" }).click();
  const dialog = page.getByRole("dialog", { name: "Create a community" });
  await dialog.getByLabel("Name").fill(name);
  await dialog.getByRole("button", { name: "Create" }).click();
  await expect(page.getByRole("heading", { name, level: 1 })).toBeVisible();
}

/** Opens the community's settings from its channels' column. */
async function openSettings(page: Page) {
  await page.getByRole("link", { name: "Community settings" }).click();
  await expect(page.getByRole("heading", { name: "Community settings", level: 1 })).toBeFocused();
}

// An owner makes a community, which starts with #general and says messages come next; adds, moves, renames and
// deletes channels; then deletes the community.
test("an owner creates a community and arranges its channels", async ({ page, account: _, phone }) => {
  await createCommunity(page, "Book club");
  const channels = page.getByRole("navigation", { name: "Channels" });
  await channels.getByRole("link", { name: "general" }).click();
  await expect(page.getByRole("heading", { name: "general", level: 2 })).toBeVisible();
  await expect(page.getByText("No messages yet")).toBeVisible();
  await expect(page).toHaveTitle("general · Book club · kipitchat");
  if (phone) {
    // The channel opens full screen, its way back first; the members are behind a button.
    await expect(channels).toBeHidden();
    const toggle = page.getByRole("button", { name: "Members" });
    await expect(toggle).toHaveAttribute("aria-expanded", "false");
    await toggle.click();
    await expect(page.getByRole("dialog", { name: "Members" }).getByText("Owner")).toBeVisible();
    // Behind the open sheet, out of the accessibility tree.
    const behind = page.getByRole("button", { name: "Members", includeHidden: true, exact: true });
    await expect(behind).toHaveAttribute("aria-controls", "members-sheet");
    await expect(behind).toHaveAttribute("aria-expanded", "true");
    await page.keyboard.press("Escape");
    await expect(toggle).toBeFocused();
    await expect(toggle).toHaveAttribute("aria-expanded", "false");
    await page.getByRole("link", { name: "Back to channels" }).click();
    await expect(channels).toBeVisible();
  } else {
    const aside = page.getByRole("complementary", { name: "Members" });
    await expect(aside.getByText("Owner")).toBeVisible();
    const toggle = page.getByRole("button", { name: "Members" });
    await expect(toggle).toHaveAttribute("aria-controls", "members");
    await expect(toggle).toHaveAttribute("aria-expanded", "true");
    await toggle.click();
    await expect(aside).toBeHidden();
    await expect(toggle).toHaveAttribute("aria-expanded", "false");
    await toggle.click();
    await expect(aside).toBeVisible();
  }

  await openSettings(page);
  const list = page.getByRole("list", { name: "Channels" });
  await page.getByRole("button", { name: "Add channel" }).click();
  const add = page.getByRole("dialog", { name: "Add a channel" });
  await add.getByLabel("Channel name").fill("Lounge");
  await add.getByRole("radio", { name: "Voice" }).click();
  await add.getByRole("button", { name: "Add channel" }).click();
  await expect(add).toBeHidden();
  await expect(list.getByRole("listitem")).toHaveText(["general", "Lounge"]);
  await page.getByRole("button", { name: "Move Lounge up" }).click();
  await expect(list.getByRole("listitem")).toHaveText(["Lounge", "general"]);
  // At the top, "up" is disabled: the focus moves to "down", not off the page.
  await expect(page.getByRole("button", { name: "Move Lounge down" })).toBeFocused();

  await page.getByRole("button", { name: "Rename general" }).click();
  const rename = page.getByRole("dialog", { name: "Rename general" });
  await rename.getByLabel("Channel name").fill("chat");
  await rename.getByRole("button", { name: "Save" }).click();
  await expect(list.getByRole("listitem")).toHaveText(["Lounge", "chat"]);
  await page.getByRole("button", { name: "Delete chat" }).click();
  await page.getByRole("alertdialog", { name: "Delete chat?" }).getByRole("button", { name: "Delete" }).click();
  await expect(list.getByRole("listitem")).toHaveText(["Lounge"]);

  await page.getByRole("button", { name: "Delete community" }).click();
  const confirm = page.getByRole("alertdialog", { name: "Delete Book club?" });
  await confirm.getByLabel('Type "Book club" to confirm').fill("Book club");
  await confirm.getByRole("button", { name: "Delete community" }).click();
  await expect(home(page)).toBeVisible();
  await expect(page.getByText("No community yet")).toBeVisible();
});

// Bo joins through an invite link; the owner makes Bo admin, bans Bo (who can't come back until the ban is lifted),
// then kicks Bo, who may join again.
test("people join through an invite link, and the owner manages them", async ({ page, account: _, bo, phone }) => {
  await createCommunity(page, "Chess");
  await openSettings(page);
  await page.getByRole("button", { name: "Create invite link" }).click();
  const link = page.getByRole("list", { name: "Invite links" }).getByText(/\/i\//);
  await expect(link).toBeVisible();
  const path = new URL((await link.textContent())!).pathname;

  const joinAs = async (who: Page) => {
    await who.goto(path);
    await expect(who.getByRole("heading", { name: "Chess", level: 1 })).toBeVisible();
    await who.getByRole("button", { name: "Join community" }).click();
  };
  await joinAs(bo);
  await expect(bo.getByRole("navigation", { name: "Channels" })).toBeVisible();
  await expect(bo.getByRole("heading", { name: "Chess", level: 1 })).toBeFocused();
  // A member's settings hold only leaving.
  await openSettings(bo);
  await expect(bo.getByRole("button", { name: "Leave community" })).toBeVisible();
  await expect(bo.getByRole("button", { name: "Create invite link" })).toBeHidden();

  const members = page.getByRole("list", { name: "Members" });
  await page.reload();
  await page.getByRole("button", { name: "Actions for Bo" }).click();
  await page.getByRole("menuitem", { name: "Make admin" }).click();
  await expect(members.getByRole("listitem").filter({ hasText: "Bo" }).getByText("Admin")).toBeVisible();

  await page.getByRole("button", { name: "Actions for Bo" }).click();
  await page.getByRole("menuitem", { name: "Ban" }).click();
  await page.getByRole("alertdialog", { name: "Ban Bo?" }).getByRole("button", { name: "Ban" }).click();
  await expect(page.getByRole("list", { name: "Bans" }).getByRole("listitem").filter({ hasText: "Bo" })).toBeVisible();
  // Bo, still on the settings, goes back to the community in the app: gone, and off the rail.
  await (phone ? bo.getByRole("link", { name: "Back" }) : mainNav(bo).getByRole("link", { name: "Chess" })).click();
  await expect(bo.getByRole("heading", { name: "Community not found" })).toBeAttached();
  await expect(mainNav(bo).getByRole("link", { name: "Chess" })).toHaveCount(0);
  await joinAs(bo);
  await expect(bo.getByRole("alert")).toHaveText("You are banned from this community.");

  await page.getByRole("button", { name: "Lift the ban of Bo" }).click();
  await expect(page.getByText("Nobody is banned.")).toBeVisible();
  await joinAs(bo);
  await expect(bo.getByRole("navigation", { name: "Channels" })).toBeVisible();

  await page.reload();
  // Cancelled, the focus goes back to Bo's menu button; done, to the list Bo left.
  const actions = page.getByRole("button", { name: "Actions for Bo" });
  await actions.click();
  await page.getByRole("menuitem", { name: "Kick" }).click();
  await page.getByRole("alertdialog", { name: "Kick Bo?" }).getByRole("button", { name: "Cancel" }).click();
  await expect(actions).toBeFocused();
  await actions.click();
  await page.getByRole("menuitem", { name: "Kick" }).click();
  await page.getByRole("alertdialog", { name: "Kick Bo?" }).getByRole("button", { name: "Kick" }).click();
  await expect(members.getByRole("listitem").filter({ hasText: "Bo" })).toHaveCount(0);
  await expect(members).toBeFocused();
  await joinAs(bo);
  await expect(bo.getByRole("navigation", { name: "Channels" })).toBeVisible();
});

// An invite link opened signed out leads to the sign-in, which stays on the invite once signed in.
test("an invite link opened signed out comes back after signing in", async ({ page, account, bo }) => {
  await createCommunity(bo, "Go club");
  await openSettings(bo);
  await bo.getByRole("button", { name: "Create invite link" }).click();
  const link = bo.getByRole("list", { name: "Invite links" }).getByText(/\/i\//);
  await expect(link).toBeVisible();
  const path = new URL((await link.textContent())!).pathname;

  await page.context().clearCookies();
  await page.goto(path);
  await expect(page.getByRole("heading", { name: "Sign in", exact: true })).toBeVisible();
  await page.getByLabel("Email").fill(account.email);
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Go club", level: 1 })).toBeVisible();
  await expect(page.getByText("1 member")).toBeVisible();
  await page.getByRole("button", { name: "Join community" }).click();
  await expect(page.getByRole("navigation", { name: "Channels" })).toBeVisible();
});
