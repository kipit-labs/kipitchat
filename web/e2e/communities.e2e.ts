import type { Page, Route, WebSocketRoute } from "@playwright/test";

import { expect, home, mainNav, openTab, orchard, PASSWORD, test } from "./fixtures";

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
  await expect(page).toHaveTitle(/Community settings, .+$/);
}

/** Makes an invite link from the community's settings, with the limits offered. */
async function newLink(page: Page) {
  await openTab(page, "Invites");
  await page.getByRole("button", { name: "New link" }).click();
  const dialog = page.getByRole("dialog", { name: "Create an invite link" });
  await dialog.getByRole("button", { name: "Create invite link" }).click();
  await expect(dialog).toBeHidden();
}

// An owner makes a community, which starts with an empty #general; adds, moves, renames and
// deletes channels.
test("an owner creates a community and arranges its channels", async ({ page, account: _, phone }) => {
  await createCommunity(page, "Book club");
  const channels = page.getByRole("navigation", { name: "Channels" });
  await channels.getByRole("link", { name: "general" }).click();
  await expect(page.getByRole("heading", { name: "general", level: 2 })).toBeVisible();
  await expect(page.getByText("No messages yet")).toBeVisible();
  await expect(page).toHaveTitle("general, Book club");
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
  await openTab(page, "Channels");
  // Each kind in a list of its own, as in the community.
  const list = page.getByRole("list", { name: "Text channels" });
  const voice = page.getByRole("list", { name: "Voice channels" });
  await expect(page.getByText("No channel yet.")).toBeVisible();
  for (const [title, name] of [["Add a text channel", "Lounge"], ["Add a voice channel", "Den"]]) {
    await page.getByRole("button", { name: title }).click();
    const add = page.getByRole("dialog", { name: title });
    await add.getByLabel("Channel name").fill(name);
    await add.getByRole("button", { name: "Add" }).click();
    await expect(add).toBeHidden();
    await expect(page.getByRole("button", { name: title })).toBeFocused();
  }
  await expect(voice.getByRole("listitem")).toHaveText(["Den"]);
  await expect(list.getByRole("listitem")).toHaveText(["general", "Lounge"]);
  // From the keyboard: Space picks it up, the arrow moves it, Space drops it.
  const handle = page.getByRole("button", { name: "Move Lounge" });
  await handle.focus();
  // What a screen reader hears says when each step has landed.
  const heard = page.getByRole("status").filter({ hasText: /Lounge/ });
  await page.keyboard.press("Space");
  await expect(heard).toHaveText(/position 2 of 2/);
  // dnd-kit listens for the arrows a moment after the pick-up: a press before that is lost, so press again.
  await expect(async () => {
    await page.keyboard.press("ArrowUp");
    await expect(heard).toHaveText("Lounge moved to position 1 of 2.", { timeout: 500 });
  }).toPass();
  await page.keyboard.press("Space");
  await expect(heard).toHaveText("Lounge dropped at position 1 of 2.");
  await expect(list.getByRole("listitem")).toHaveText(["Lounge", "general"]);
  await expect(handle).toBeFocused();
  // Dragged by its handle above Lounge, general goes back to the top.
  const top = (await list.getByRole("listitem").first().boundingBox())!;
  const from = (await page.getByRole("button", { name: "Move general" }).boundingBox())!;
  await page.mouse.move(from.x + from.width / 2, from.y + from.height / 2);
  await page.mouse.down();
  for (const step of [0.25, 0.5, 0.75, 1]) await page.mouse.move(from.x + from.width / 2, from.y + (top.y + 4 - from.y) * step);
  const saved = page.waitForResponse((r) => r.url().endsWith("/channels/order") && r.ok());
  await page.mouse.up();
  await expect(list.getByRole("listitem")).toHaveText(["general", "Lounge"]);
  await saved;
  await page.reload();
  await expect(list.getByRole("listitem")).toHaveText(["general", "Lounge"]);

  // From the row's menu, whose button gets the focus back.
  const actions = page.getByRole("button", { name: "Actions for general" });
  await actions.click();
  await page.getByRole("menuitem", { name: "Rename" }).click();
  const rename = page.getByRole("dialog", { name: "Rename general" });
  await rename.getByLabel("Channel name").fill("chat");
  await rename.getByRole("button", { name: "Save" }).click();
  await expect(list.getByRole("listitem")).toHaveText(["chat", "Lounge"]);
  const chat = page.getByRole("button", { name: "Actions for chat" });
  await expect(chat).toBeFocused();
  const confirmDelete = page.getByRole("alertdialog", { name: "Delete chat?" });
  await chat.click();
  await page.getByRole("menuitem", { name: "Delete" }).click();
  await confirmDelete.getByRole("button", { name: "Cancel" }).click();
  await expect(chat).toBeFocused();
  await chat.click();
  await page.getByRole("menuitem", { name: "Delete" }).click();
  await confirmDelete.getByRole("button", { name: "Delete" }).click();
  await expect(list.getByRole("listitem")).toHaveText(["Lounge"]);
  await expect(page.getByRole("group", { name: "Channels" })).toBeFocused();
});

// Renamed, the community has its new name everywhere at once; its owner deletes it by typing that name.
test("an owner renames and deletes a community", async ({ page, account: _ }) => {
  await createCommunity(page, "Book club");
  await openSettings(page);
  await page.getByRole("group", { name: "Name" }).getByRole("button", { name: "Change" }).click();
  const renameAll = page.getByRole("dialog", { name: "Rename the community" });
  await expect(renameAll.getByLabel("Name")).toHaveValue("Book club");
  await renameAll.getByLabel("Name").fill("Readers");
  await renameAll.getByRole("button", { name: "Save" }).click();
  await expect(page.getByRole("group", { name: "Name" })).toContainText("Readers");
  await expect(page).toHaveTitle("Community settings, Readers");
  await page.getByRole("button", { name: "Delete community" }).click();
  const confirm = page.getByRole("alertdialog", { name: "Delete Readers?" });
  await confirm.getByLabel('Type "Readers" to confirm').fill("Readers");
  await confirm.getByRole("button", { name: "Delete community" }).click();
  await expect(home(page)).toBeVisible();
  await expect(page.getByRole("link", { name: "Readers" })).toHaveCount(0);
});

// From 768px a community opens on the channel last open in it on this device, else its first text one; phones show its
// channels. The address is replaced, so Back leaves the community.
test("a community opens where you left it", async ({ page, account, phone }) => {
  await createCommunity(page, "Book club");
  const id = new URL(page.url()).pathname.split("/")[2];
  const { channels } = await (await page.request.get(`/api/communities/${id}`)).json();
  const path = () => new URL(page.url()).pathname;
  const title = page.getByRole("heading", { name: "Book club", level: 1 });
  const nav = page.getByRole("navigation", { name: "Channels" });
  const open = (name: string) => page.getByRole("heading", { name, level: 2, exact: true });
  const tile = mainNav(page).getByRole("link", { name: "Book club" });
  const addPlums = async () => (await (await page.request.post("/api/channels", { data: { community_id: id, kind: "text", name: "plums" } })).json()).id as string;
  if (phone) {
    await expect(nav).toBeVisible();
    expect(path()).toBe(`/c/${id}`);
    await addPlums();
    await page.reload();
    await nav.getByRole("link", { name: "plums" }).click();
    await expect(open("plums")).toBeVisible();
    await page.getByRole("link", { name: "Back to channels" }).click();
    await expect(title).toBeFocused();
    await mainNav(page).getByRole("link", { name: "Messages" }).click();
    await tile.click();
    await expect(title).toBeFocused();
    await expect(nav).toBeVisible();
    expect(path()).toBe(`/c/${id}`);
    return;
  }
  // Just made: its first text channel. Back leaves it.
  await expect(open("general")).toBeVisible();
  await expect.poll(path).toBe(`/c/${id}/${channels[0].id}`);
  await page.goBack();
  await expect(home(page)).toBeVisible();
  expect(path()).toBe("/");

  const plums = await addPlums();
  await tile.click();
  await nav.getByRole("link", { name: "plums" }).click();
  await expect(open("plums")).toBeVisible();
  await mainNav(page).getByRole("link", { name: "Messages" }).click();
  await expect(home(page)).toBeFocused();
  await tile.click();
  await expect(open("plums")).toBeVisible();
  await expect(title).toBeFocused();
  await expect.poll(path).toBe(`/c/${id}/${plums}`);
  // Its own link, followed from inside it, leads nowhere new: one Back still leaves.
  await tile.click();
  await expect(open("plums")).toBeVisible();
  await expect.poll(path).toBe(`/c/${id}/${plums}`);
  await page.goBack();
  await expect(home(page)).toBeVisible();
  // After a page load too.
  await page.goto(`/c/${id}`);
  await expect(open("plums")).toBeVisible();

  // Deleted while elsewhere in the app, which still lists it: the first one.
  await mainNav(page).getByRole("link", { name: "Messages" }).click();
  await expect(home(page)).toBeVisible();
  expect((await page.request.delete(`/api/channels/${plums}`)).ok(), "delete").toBeTruthy();
  await tile.click();
  await expect(open("general")).toBeVisible();
  await expect.poll(path).toBe(`/c/${id}/${channels[0].id}`);
  await expect(title).toBeFocused();
  // An address someone followed isn't changed.
  await page.goto(`/c/${id}/${plums}`);
  await expect(open("Channel not found")).toBeVisible();
  expect(path()).toBe(`/c/${id}/${plums}`);

  // Signed out, nothing of it stays on the device.
  const kept = () => page.evaluate((id) => JSON.stringify(Object.values(localStorage)).includes(id), id);
  expect(await kept()).toBe(true);
  await page.goto("/settings");
  await page.getByRole("button", { name: "Sign out" }).first().click();
  await expect(page.getByRole("heading", { name: "Sign in", exact: true })).toBeVisible();
  await expect.poll(kept).toBe(false);
  await page.getByLabel("Email").fill(account.email);
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await tile.click();
  await expect(open("general")).toBeVisible();
});

// Bo joins through an invite link; the owner makes Bo admin, bans Bo (who can't come back until the ban is lifted),
// then kicks Bo, who may join again.
test("people join through an invite link, and the owner manages them", async ({ page, account: _, bo }) => {
  await createCommunity(page, "Chess");
  await openSettings(page);
  await newLink(page);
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
  await expect(bo.getByRole("button", { name: "Change" })).toHaveCount(0);
  await expect(bo.getByRole("tab", { includeHidden: true })).toHaveCount(0);
  await expect(bo.getByRole("main").getByRole("button", { name: "Invite people" })).toHaveCount(0);

  const members = page.getByRole("list", { name: "Members" });
  await openTab(page, "Members");
  await page.reload(); // the address keeps the page
  await page.getByRole("button", { name: "Actions for Bo" }).click();
  await page.getByRole("menuitem", { name: "Make admin" }).click();
  await expect(page.getByRole("list", { name: "Admins" }).getByRole("listitem").filter({ hasText: "Bo" }).getByText("Admin")).toBeVisible();
  await expect(page.getByText("Nobody else yet.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Actions for Bo" })).toBeFocused();
  await expect(page.getByText("Bo is now an admin")).toBeVisible();

  await page.getByRole("button", { name: "Actions for Bo" }).click();
  await page.getByRole("menuitem", { name: "Ban" }).click();
  await page.getByRole("alertdialog", { name: "Ban Bo?" }).getByRole("button", { name: "Ban" }).click();
  await expect(page.getByRole("list", { name: "Banned" }).getByRole("listitem").filter({ hasText: "Bo" })).toBeVisible();
  await expect(page.getByText("Bo was banned")).toBeVisible();
  // Bo, still on its settings, is told at once, and the community is off the rail.
  await expect(bo.getByRole("heading", { name: "You're no longer in Chess" })).toBeAttached();
  await expect(mainNav(bo).getByRole("link", { name: "Chess" })).toHaveCount(0);
  await joinAs(bo);
  await expect(bo.getByRole("alert")).toHaveText("You are banned from this community.");

  await page.getByRole("button", { name: "Lift the ban of Bo" }).click();
  await expect(page.getByText("Nobody is banned.")).toBeVisible();
  await joinAs(bo);
  await expect(bo.getByRole("navigation", { name: "Channels" })).toBeVisible();

  await page.reload();
  // Cancelled, the focus goes back to Bo's menu button; done, to the lists Bo left.
  const actions = page.getByRole("button", { name: "Actions for Bo" });
  await actions.click();
  await page.getByRole("menuitem", { name: "Kick" }).click();
  await page.getByRole("alertdialog", { name: "Kick Bo?" }).getByRole("button", { name: "Cancel" }).click();
  await expect(actions).toBeFocused();
  await actions.click();
  await page.getByRole("menuitem", { name: "Kick" }).click();
  await page.getByRole("alertdialog", { name: "Kick Bo?" }).getByRole("button", { name: "Kick" }).click();
  await expect(members.getByRole("listitem").filter({ hasText: "Bo" })).toHaveCount(0);
  await expect(page.getByRole("group", { name: "Everyone in the community" })).toBeFocused();
  await expect(page.getByText("Bo was kicked")).toBeVisible();
  await joinAs(bo);
  await expect(bo.getByRole("navigation", { name: "Channels" })).toBeVisible();
});

// An invite link opened signed out says what it is and leads to the sign-in, which stays on the invite once signed in.
test("an invite link opened signed out comes back after signing in", async ({ page, account, bo }) => {
  await createCommunity(bo, "Go club");
  await openSettings(bo);
  await newLink(bo);
  const link = bo.getByRole("list", { name: "Invite links" }).getByText(/\/i\//);
  await expect(link).toBeVisible();
  const path = new URL((await link.textContent())!).pathname;

  await page.context().clearCookies();
  await page.goto(path);
  await page.getByRole("button", { name: "Sign in to join" }).click();
  await expect(page.getByRole("heading", { name: "Sign in", exact: true })).toBeVisible();
  await page.getByLabel("Email").fill(account.email);
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Go club", level: 1 })).toBeVisible();
  await expect(page.getByText("1 member")).toBeVisible();
  await page.getByRole("button", { name: "Join community" }).click();
  await expect(page.getByRole("navigation", { name: "Channels" })).toBeVisible();
});

test.describe("the server failing", () => {
  // No service worker: it would answer the requests page.route changes.
  test.use({ serviceWorkers: "block" });

  // As during a restart: the socket closes, the tab gets the focus back, and what they refresh fails.
  test("keeps the open community and what is being written", async ({ page, account: _ }) => {
    let up = true;
    const sockets: WebSocketRoute[] = [];
    await page.routeWebSocket(/\/api\/ws$/, (ws) => {
      if (!up) return; // no answer: each close would start the sign-in check over
      ws.connectToServer();
      sockets.push(ws);
    });
    await page.reload(); // its socket goes through the route from here
    await createCommunity(page, "Book club");
    await page.getByRole("navigation", { name: "Channels" }).getByRole("link", { name: "general" }).click();
    const composer = page.getByRole("textbox", { name: "Message #general" });
    await composer.fill("first");
    await page.getByRole("button", { name: "Send", exact: true }).click();
    await expect(page.getByRole("list", { name: "Messages in #general" }).getByText("first")).toBeVisible();
    await expect(composer).toHaveValue("");
    await composer.fill("half a thought");

    const fails = (route: Route) => route.fulfill({ status: 503, body: "" });
    await page.route("**/api/**", fails);
    // Each request is tried three times before it counts as failed.
    const failed = (path: RegExp) => {
      let n = 0;
      return page.waitForResponse((r) => path.test(new URL(r.url()).pathname) && r.status() === 503 && ++n === 3);
    };
    const all = Promise.all([/^\/api\/auth\/state$/, /^\/api\/communities\/[^/]+$/].map(failed));
    up = false;
    for (const ws of sockets) await ws.close();
    await page.evaluate(() => window.dispatchEvent(new Event("visibilitychange")));
    await all;
    // A failure shows once its answer is handled: the page still answers after it.
    await composer.press("End");
    await composer.pressSequentially(", finished");
    await expect(composer).toHaveValue("half a thought, finished");
    await expect(page.getByRole("list", { name: "Messages in #general" }).getByText("first")).toBeVisible();

    up = true;
    // Opened meanwhile, it says the server failed, not that the community is gone, and Retry brings it back.
    await page.unroute("**/api/**", fails);
    await page.route("**/api/communities/*", fails);
    await page.reload();
    await expect(page.getByRole("heading", { name: "Couldn't open the community" })).toBeAttached();
    await page.unroute("**/api/communities/*", fails);
    await page.getByRole("button", { name: "Retry" }).click();
    await expect(composer).toBeVisible();
  });
});

// Ana adds, renames, moves and deletes channels: Bo, with the community open all along, sees each change without a reload.
test("channels added, renamed, moved and deleted show in open tabs", async ({ page, account: _, bo }) => {
  const { id, general } = await orchard(page, bo);
  await bo.goto(`/c/${id}`);
  const list = bo.getByRole("list", { name: "Text channels" }).getByRole("link");
  await expect(list).toHaveText(["general"]);

  const added = await page.request.post("/api/channels", { data: { community_id: id, kind: "text", name: "plums" } });
  expect(added.ok(), "add").toBeTruthy();
  const { id: plums } = await added.json();
  await expect(list).toHaveText(["general", "plums"]);
  expect((await page.request.patch(`/api/channels/${plums}`, { data: { name: "pears" } })).ok(), "rename").toBeTruthy();
  await expect(list).toHaveText(["general", "pears"]);
  expect((await page.request.put(`/api/communities/${id}/channels/order`, { data: { ids: [plums, general] } })).ok(), "move").toBeTruthy();
  await expect(list).toHaveText(["pears", "general"]);
  expect((await page.request.delete(`/api/channels/${plums}`)).ok(), "delete").toBeTruthy();
  await expect(list).toHaveText(["general"]);
});
