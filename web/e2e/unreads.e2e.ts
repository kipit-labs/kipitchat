import type { Page } from "@playwright/test";

import { expect, mainNav, openSettings, test } from "./fixtures";

/** A community "Orchard" of page's with other in it; returns its id and its #general's. */
async function orchard(page: Page, other: Page): Promise<{ id: string; general: string }> {
  const c = await (await page.request.post("/api/communities", { data: { name: "Orchard" } })).json();
  const { channels } = await (await page.request.get(`/api/communities/${c.id}`)).json();
  const { code } = await (await page.request.post(`/api/communities/${c.id}/invites`, { data: {} })).json();
  expect((await other.request.post(`/api/invites/${code}`)).ok(), "join").toBeTruthy();
  return { id: c.id, general: channels[0].id };
}

/** who says body in channel, through the API. */
async function say(who: Page, channel: string, body: string) {
  const res = await who.request.post(`/api/channels/${channel}/messages`, { data: { nonce: crypto.randomUUID(), body } });
  expect(res.ok(), "send").toBeTruthy();
}

const railLink = (page: Page, name: string) => mainNav(page).getByRole("link", { name, exact: true });
const channelLink = (page: Page, name: string) =>
  page.getByRole("navigation", { name: "Channels", exact: true }).getByRole("link", { name, exact: true });

// Bo mentions Ana while she looks elsewhere: the rail, the channel list and the tab's title count it, on each of her
// tabs. She opens the channel: the new messages are marked, and every tab of hers clears.
test("mentions show until read, on every tab", async ({ page, account: _, bo }) => {
  const { id, general } = await orchard(page, bo);
  await say(page, general, "who's picking?"); // her own message: read up to it
  const other = await page.context().newPage();
  for (const p of [page, other]) {
    await p.goto(`/c/${id}`);
    await expect(channelLink(p, "general")).toBeVisible();
  }
  await say(bo, general, "the apples are in");
  for (const p of [page, other]) {
    await expect(railLink(p, "Orchard, unread")).toBeVisible();
    await expect(channelLink(p, "general, unread")).toBeVisible();
    await expect(p).toHaveTitle(/^• Orchard · kipitchat$/);
  }
  await say(bo, general, "@Ana bring a basket");
  for (const p of [page, other]) {
    await expect(railLink(p, "Orchard, 1 mention")).toBeVisible();
    await expect(channelLink(p, "general, 1 mention")).toBeVisible();
    await expect(p).toHaveTitle(/^\(1\) Orchard · kipitchat$/);
  }

  await channelLink(page, "general, 1 mention").click();
  await expect(page.getByRole("heading", { name: "general", level: 2 })).toBeVisible();
  await expect(page.getByRole("list", { name: "Messages in #general" }).getByRole("listitem").filter({ hasText: /^New messages$/ })).toBeVisible();
  await expect(page).toHaveTitle("general · Orchard · kipitchat");
  // Read there, read here: her other tab clears without a reload.
  await expect(railLink(other, "Orchard")).toBeVisible();
  await expect(channelLink(other, "general")).toBeVisible();
  await expect(other).toHaveTitle("Orchard · kipitchat");

  // While she reads the channel, what comes in is read at once.
  await say(bo, general, "@Ana thanks");
  await expect(page.getByRole("list", { name: "Messages in #general" }).getByRole("listitem").filter({ hasText: "thanks" })).toBeVisible();
  await expect.poll(async () => (await (await page.request.get("/api/unreads")).json())[0]).toMatchObject({ unread: false, mentions: 0 });
  await expect(other).toHaveTitle("Orchard · kipitchat");
});

// The bells set what pushes, by keyboard: a channel follows its community until given its own level.
test("notification levels are set from the bells by keyboard", async ({ page, account: _, bo, phone }) => {
  const { id, general } = await orchard(page, bo);
  await page.goto(`/c/${id}/${general}`);
  await expect(page.getByRole("heading", { name: "general", level: 2 })).toBeVisible();

  // Opens the bell's menu with Enter, goes to level with key (the menu opens on its first level), picks it with Enter.
  const choose = async (bell: string, key: "Home" | "End", level: string) => {
    await page.getByRole("button", { name: bell }).focus();
    await page.keyboard.press("Enter");
    await expect(page.getByRole("menuitemradio").first()).toBeFocused();
    await page.keyboard.press(key);
    await expect(page.getByRole("menuitemradio", { name: level })).toBeFocused();
    await page.keyboard.press("Enter");
    await expect(page.getByRole("menu")).toBeHidden();
  };
  const checked = async (bell: string, level: string) => {
    await page.getByRole("button", { name: bell }).click();
    await expect(page.getByRole("menuitemradio", { name: level })).toBeChecked();
    await page.keyboard.press("Escape");
  };

  await checked("Notifications for #general", "Community default (Only mentions)");
  await choose("Notifications for #general", "End", "Nothing");
  await expect.poll(async () => (await (await page.request.get("/api/unreads")).json())[0].notify).toBe("none");
  await checked("Notifications for #general", "Nothing");

  // The community's bell sits over its channels: on a phone, back to them.
  if (phone) await page.getByRole("link", { name: "Back to channels" }).click();
  await choose("Notifications for Orchard", "Home", "All messages");
  await expect.poll(async () => (await (await page.request.get(`/api/communities/${id}`)).json()).notify).toBe("all");
  if (phone) await channelLink(page, "general").click();
  await choose("Notifications for #general", "Home", "Community default (All messages)");
  await expect.poll(async () => (await (await page.request.get("/api/unreads")).json())[0].notify).toBe("");
});

// Nothing asks to notify on load: the browser is asked only when the switch is tapped (here, refused), and nothing
// subscribes before it's allowed. The browser's permission is stubbed: headless browsers refuse it outright.
test("notifications are asked for only on a tap", async ({ page, account: _, phone }) => {
  await page.addInitScript(() => {
    if (!("Notification" in window)) return;
    const w = window as unknown as { asked: number };
    w.asked = 0;
    Object.defineProperty(Notification, "permission", { get: () => (w.asked ? "denied" : "default") });
    Notification.requestPermission = async () => (w.asked++, "denied");
  });
  await page.reload();
  const asked = () => page.evaluate(() => (window as unknown as { asked?: number }).asked ?? 0);
  const subscribed = () =>
    page.evaluate(async () => "serviceWorker" in navigator && !!(await (await navigator.serviceWorker.ready).pushManager.getSubscription()));
  await openSettings(page);
  await expect(page.getByText("Get notified on this device")).toBeVisible();
  expect(await asked()).toBe(0);
  if (phone) {
    // WebKit at iPhone size: push only in the app on the home screen.
    await expect(page.getByText(/add kipitchat to your home screen|can't show notifications/)).toBeVisible();
    return;
  }
  const toggle = page.getByRole("switch", { name: "Notifications on this device" });
  await expect(toggle).toBeEnabled();
  await toggle.click();
  await expect(page.getByText("Notifications are blocked for this site")).toBeVisible();
  expect(await asked()).toBe(1);
  expect(await subscribed()).toBe(false);
});
