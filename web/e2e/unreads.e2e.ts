import type { Page } from "@playwright/test";

import { expect, joinArchive, mainNav, openSettings, orchard, say, test } from "./fixtures";

const railLink = (page: Page, name: string) => mainNav(page).getByRole("link", { name, exact: true });
const channelLink = (page: Page, name: string) =>
  page.getByRole("navigation", { name: "Channels", exact: true }).getByRole("link", { name, exact: true });

// Bo mentions Ana while she looks elsewhere: the rail, the channel list and the tab's title count it, on each of her
// tabs. She opens the channel: the new messages are marked, and every tab of hers clears.
test("mentions show until read, on every tab", async ({ page, account: _, bo, phone }) => {
  const { id, general } = await orchard(page, bo);
  // Elsewhere: on a desktop another channel, one being always open there.
  const plums = (await (await page.request.post("/api/channels", { data: { community_id: id, kind: "text", name: "plums" } })).json()).id;
  const elsewhere = phone ? `/c/${id}` : `/c/${id}/${plums}`;
  const orchardTitle = phone ? "Orchard · kipitchat" : "plums · Orchard · kipitchat";
  await say(page, general, "who's picking?"); // her own message: read up to it
  const other = await page.context().newPage();
  for (const p of [page, other]) {
    await p.goto(elsewhere);
    await expect(channelLink(p, "general")).toBeVisible();
  }
  await say(bo, general, "the apples are in");
  for (const p of [page, other]) {
    await expect(railLink(p, "Orchard, unread")).toBeVisible();
    await expect(channelLink(p, "general, unread")).toBeVisible();
    await expect(p).toHaveTitle(`• ${orchardTitle}`);
  }
  await say(bo, general, "@Ana bring a basket");
  for (const p of [page, other]) {
    await expect(railLink(p, "Orchard, 1 mention")).toBeVisible();
    await expect(channelLink(p, "general, 1 mention")).toBeVisible();
    await expect(p).toHaveTitle(`(1) ${orchardTitle}`);
  }

  await channelLink(page, "general, 1 mention").click();
  await expect(page.getByRole("heading", { name: "general", level: 2 })).toBeVisible();
  await expect(page.getByRole("list", { name: "Messages in #general" }).getByRole("listitem").filter({ hasText: /^New messages$/ })).toBeVisible();
  await expect(page).toHaveTitle("general · Orchard · kipitchat");
  // Read there, read here: her other tab clears without a reload.
  await expect(railLink(other, "Orchard")).toBeVisible();
  await expect(channelLink(other, "general")).toBeVisible();
  await expect(other).toHaveTitle(orchardTitle);

  // While she reads the channel, what comes in is read at once.
  await say(bo, general, "@Ana thanks");
  await expect(page.getByRole("list", { name: "Messages in #general" }).getByRole("listitem").filter({ hasText: "thanks" })).toBeVisible();
  await expect.poll(async () => (await (await page.request.get("/api/unreads")).json())[0]).toMatchObject({ unread: false, mentions: 0 });
  await expect(other).toHaveTitle(orchardTitle);
});

// Bo's messages count as read once the end of the list shows, not before: not when Ana opens the channel at an older
// message, nor while she is scrolled up. One button leads to the end.
test("messages below what shows stay unread", async ({ page, account: _, bo }) => {
  const { id, general } = await orchard(page, bo);
  const unread = async () => (await (await page.request.get("/api/unreads")).json())[0];
  const list = page.getByRole("list", { name: "Messages in #general" });
  const newest = page.getByRole("button", { name: "Back to the newest" });
  await say(page, general, "the very first word");
  for (let i = 0; i < 3; i++) await say(page, general, Array.from({ length: 40 }, (_, j) => `line ${j}`).join("\n"));
  await say(bo, general, "@Ana bring a basket");
  const first = (await (await page.request.get(`/api/channels/${general}/messages`)).json())[0].id;

  await page.goto(`/c/${id}/${general}?m=${first}`);
  await expect(list.getByText("the very first word")).toBeInViewport();
  await expect(newest).toBeVisible();
  await expect(page).toHaveTitle("(1) general · Orchard · kipitchat");
  expect(await unread()).toMatchObject({ unread: true, mentions: 1 });
  await newest.click();
  await expect(list.getByText("bring a basket")).toBeInViewport();
  await expect(newest).toHaveCount(0);
  await expect(page).toHaveTitle("general · Orchard · kipitchat");
  await expect.poll(unread).toMatchObject({ unread: false, mentions: 0 });

  await list.evaluate((el) => el.scrollTo({ top: 0 }));
  await expect(newest).toBeVisible();
  await say(bo, general, "@Ana and a ladder");
  await expect(list.getByText("and a ladder")).toBeAttached();
  await expect(page).toHaveTitle("(1) general · Orchard · kipitchat");
  expect(await unread()).toMatchObject({ unread: true, mentions: 1 });
  await list.evaluate((el) => el.scrollTo({ top: el.scrollHeight }));
  await expect(newest).toHaveCount(0);
  await expect(page).toHaveTitle("general · Orchard · kipitchat");
  await expect.poll(unread).toMatchObject({ unread: false, mentions: 0 });
});

const newLine = (page: Page) => page.getByRole("listitem").filter({ hasText: /^New messages$/ });
const tall = (word: string) => [word, ...Array.from({ length: 40 }, (_, i) => `line ${i}`)].join("\n");

// Bo wrote more than a screen while Ana was elsewhere: she finds the channel where she left it, with how many there are,
// and they are read once she gets to the end.
test("a channel opens at its first new message", async ({ page, account: _, bo, phone }) => {
  const { id, general } = await orchard(page, bo);
  await say(page, general, tall("before"));
  await page.goto(`/c/${id}/${general}`);
  const list = page.getByRole("list", { name: "Messages in #general" });
  await expect(list.getByText("line 39")).toBeInViewport();
  await page.getByRole("link", { name: phone ? "Back to channels" : "Community settings" }).click();
  await expect(list).toHaveCount(0);
  for (const word of ["pears", "figs", "nuts"]) await say(bo, general, tall(word));
  await page.goBack();
  await expect(newLine(page)).toBeInViewport();
  await expect(list.getByText("pears")).toBeInViewport();
  const newest = page.getByRole("button", { name: "Back to the newest (3 new)" });
  await expect(newest).toBeVisible();
  expect((await (await page.request.get("/api/unreads")).json())[0]).toMatchObject({ unread: true });
  await newest.click();
  await expect(list.getByText("line 39").last()).toBeInViewport();
  await expect.poll(async () => (await (await page.request.get("/api/unreads")).json())[0]).toMatchObject({ unread: false });
  await expect(page.getByRole("button", { name: /Back to the newest/ })).toHaveCount(0);
});

// On a desktop a community opens on a channel at once: that one too opens where Ana left it, loaded already or not.
test("a community opens its channel at the first new message", async ({ page, account: _, bo, phone }) => {
  const { id, general } = await orchard(page, bo);
  await say(page, general, tall("before"));
  const list = page.getByRole("list", { name: "Messages in #general" });
  for (const words of [["pears", "figs"], ["nuts", "plums"]]) {
    if (words[0] === "pears") await page.goto("/");
    else await mainNav(page).getByRole("link", { name: "Messages" }).click();
    await expect(list).toHaveCount(0);
    for (const word of words) await say(bo, general, tall(word));
    await railLink(page, "Orchard, unread").click();
    if (phone) await channelLink(page, "general, unread").click();
    await expect.poll(() => new URL(page.url()).pathname).toBe(`/c/${id}/${general}`);
    await expect(page.getByRole("button", { name: "Back to the newest (2 new)" })).toBeVisible();
    await expect(newLine(page)).toBeInViewport();
    await expect(list.getByText(words[0]!)).toBeInViewport();
    expect((await (await page.request.get("/api/unreads")).json())[0]).toMatchObject({ unread: true });
    await page.getByRole("button", { name: "Back to the newest (2 new)" }).click();
    await expect(page.getByRole("button", { name: /Back to the newest/ })).toHaveCount(0);
    await expect(page).toHaveTitle("general · Orchard · kipitchat");
    if (phone) await page.getByRole("link", { name: "Back to channels" }).click();
  }
});

test("the button back to the newest fits the smallest phone, in French", async ({ page, account: _ }) => {
  const { id, general } = await joinArchive(page);
  const [oldest] = await (await page.request.get(`/api/channels/${general}/messages`)).json();
  expect((await page.request.put(`/api/channels/${general}/read`, { data: { last_read_id: oldest.id } })).ok(), "read").toBeTruthy();
  expect((await page.request.patch("/api/me", { data: { language: "fr" } })).ok(), "French").toBeTruthy();
  await page.setViewportSize({ width: 320, height: 640 });
  await page.goto(`/c/${id}/${general}`);
  await expect(page.getByRole("button", { name: /derniers messages.*\d+\+? nouveaux\)$/i })).toBeInViewport({ ratio: 1 });
});

// Further back than what loads at once, the line stays before the same message while older and newer ones load around.
test("a channel opens at its first new message, however many came", async ({ page, account: _ }) => {
  const { id, general } = await joinArchive(page);
  const seen: { id: string; body: string }[] = [];
  for (let i = 0; i < 3; i++) seen.unshift(...(await (await page.request.get(`/api/channels/${general}/messages${i ? `?before=${seen[0]!.id}` : ""}`)).json()));
  const [last, first] = seen.slice(9, 11);
  expect((await page.request.put(`/api/channels/${general}/read`, { data: { last_read_id: last!.id } })).ok(), "read").toBeTruthy();
  await page.goto(`/c/${id}/${general}`);
  const list = page.getByRole("list", { name: "Messages in #general" });
  const item = (m?: { body: string }) => list.getByRole("listitem").filter({ hasText: m!.body.slice(0, 10) });
  await expect(newLine(page)).toBeInViewport();
  await expect(item(first)).toBeInViewport();
  await expect(page.getByRole("button", { name: /^Back to the newest \(\d+\+ new\)$/ })).toBeVisible();
  const before = () => newLine(page).evaluate((li) => li.nextElementSibling?.textContent);
  expect(await before()).toContain(first!.body.slice(0, 10));
  await list.evaluate((el) => el.scrollTo({ top: 0 }));
  await expect(item(seen[0])).toBeAttached();
  await list.evaluate((el) => el.scrollTo({ top: el.scrollHeight }));
  await expect(item(seen[100])).toBeAttached();
  expect(await before()).toContain(first!.body.slice(0, 10));
  const unread = async () => (await (await page.request.get("/api/unreads")).json()).find((u: { channel_id: string }) => u.channel_id === general);
  expect(await unread()).toMatchObject({ unread: true, last_read_id: last!.id });
});

// The line is for what Ana missed: not for what she watches come. Scrolled up, she misses some; her answer says she
// has read them, and shows.
test("the line of new messages is for those missed, until answered", async ({ page, account: _, bo, phone }) => {
  const { id, general } = await orchard(page, bo);
  await say(page, general, tall("before"));
  await page.goto(`/c/${id}/${general}`);
  const list = page.getByRole("list", { name: "Messages in #general" });
  await expect(list.getByText("line 39")).toBeInViewport();
  await say(bo, general, "watched");
  await expect(list.getByText("watched")).toBeInViewport();
  await expect(page).toHaveTitle("general · Orchard · kipitchat");
  await expect(newLine(page)).toHaveCount(0);

  await list.evaluate((el) => el.scrollTo({ top: 0 }));
  await expect(page.getByRole("button", { name: "Back to the newest", exact: true })).toBeVisible();
  await say(bo, general, "missed");
  await expect(page.getByRole("button", { name: "Back to the newest (1 new)" })).toBeVisible();
  await expect(newLine(page)).toHaveCount(1);
  await expect(list.getByText("before")).toBeInViewport();
  const composer = page.getByRole("textbox", { name: "Message #general" });
  await composer.fill("my answer");
  if (phone) await page.getByRole("button", { name: "Send", exact: true }).click();
  else await composer.press("Enter");
  await expect(list.getByText("my answer")).toBeInViewport();
  await expect(newLine(page)).toHaveCount(0);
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

  // The community's bell sits over its channels: on a phone, back to them, once the page has taken the focus.
  if (phone) {
    await page.getByRole("link", { name: "Back to channels" }).click();
    await expect(page.getByRole("heading", { name: "Orchard", level: 1 })).toBeFocused();
  }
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
