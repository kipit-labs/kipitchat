import type { BrowserContext, Page, Route } from "@playwright/test";

import { expect, home, homepage, orchard, test } from "./fixtures";

const card = (page: Page) => page.getByRole("region", { name: "Install kipitchat" });

/** What Chrome fires when the app can be installed, faked: it records the prompt, and the user accepts. */
async function offerInstall(page: Page) {
  await page.evaluate(() => {
    const e = new Event("beforeinstallprompt", { cancelable: true });
    Object.assign(e, {
      prompt: async () => void ((window as unknown as { prompted?: boolean }).prompted = true),
      userChoice: Promise.resolve({ outcome: "accepted" }),
    });
    window.dispatchEvent(e);
  });
}

// Chrome and Android hold their install prompt for the card's button; iPhones can't be prompted, so the card says
// where Safari keeps it.
test("the home screen offers to install the app", async ({ page, account: _, phone }) => {
  await expect(home(page)).toBeVisible();
  if (phone) {
    await expect(card(page)).toContainText("In Safari, tap Share, then Add to Home Screen.");
    await expect(card(page).getByRole("button", { name: "Install" })).toBeHidden();
    return;
  }
  await expect(card(page)).toBeHidden();
  await offerInstall(page);
  await card(page).getByRole("button", { name: "Install" }).click();
  await expect(card(page)).toBeHidden();
  await expect(home(page)).toBeFocused(); // not dropped to the body with the button
  expect(await page.evaluate(() => (window as unknown as { prompted?: boolean }).prompted)).toBe(true);
});

// Hidden once is hidden for good on this device: not back on the next visit.
test("the install card stays dismissed", async ({ page, account: _, phone }) => {
  await expect(home(page)).toBeVisible();
  if (!phone) await offerInstall(page);
  await card(page).getByRole("button", { name: "Hide" }).click();
  await expect(card(page)).toBeHidden();
  await expect(home(page)).toBeFocused();
  await page.reload();
  await expect(home(page)).toBeVisible();
  if (!phone) await offerInstall(page);
  await expect(card(page)).toBeHidden();
});

// Hidden when the card was kipitchat's own, under another key: still hidden.
test("an install card hidden in an older version stays hidden", async ({ page, account: _, phone }) => {
  await expect(home(page)).toBeVisible();
  await page.evaluate(() => localStorage.setItem("kipitchat.install-dismissed", "1"));
  await page.reload();
  await expect(home(page)).toBeVisible();
  if (!phone) await offerInstall(page);
  await expect(card(page)).toBeHidden();
});

/** Makes the kept shell an older release's, whose script is an empty one, with a font of its own. */
async function keepOldRelease(page: Page) {
  await page.evaluate(async () => {
    const html = { headers: { "Content-Type": "text/html" } };
    await (await caches.open("app-shell")).put("/", new Response('<script src="/assets/index-old.js"></script>', html));
    const assets = await caches.open("app-assets");
    await assets.put("/assets/index-old.js", new Response("", { headers: { "Content-Type": "text/javascript" } }));
    await assets.put("/assets/font-old.woff2", new Response("", { headers: { "Content-Type": "font/woff2" } }));
  });
}

/** The service worker controls the page: what it keeps opens the app with no signal. */
async function controlled(page: Page) {
  await page.evaluate(() => navigator.serviceWorker.ready);
  await page.reload();
  await expect.poll(() => page.evaluate(() => navigator.serviceWorker.controller !== null)).toBe(true);
  await expect(home(page)).toBeVisible();
}

// Once opened, the app opens again with no signal, says it's offline rather than showing old messages as live, and
// carries on by itself when the signal is back.
test("the app opens offline and says so", async ({ page, context, account: _ }) => {
  await controlled(page);
  const stale = page.getByRole("status").getByText("You're offline: what you see may be out of date.");
  await context.setOffline(true);
  await expect(stale).toBeVisible();
  // The kept page is the server's response, its security headers with it.
  expect((await page.reload())?.headers()["content-security-policy"]).toContain("default-src 'self'");
  await expect(page.getByRole("status").getByText("You're offline. kipitchat opens when the connection is back.")).toBeVisible();
  await expect(home(page)).toBeHidden();
  await context.setOffline(false);
  await expect(home(page)).toBeVisible();
  await expect(stale).toBeHidden();
});

// A release's index.html replaces the shell kept from the last one, and the last one's files go: no stuck version, and
// no pile of old fonts.
test("a new release replaces the kept shell", async ({ page, request, account: _ }) => {
  expect((await request.get("/sw.js")).headers()["cache-control"]).toBe("no-cache");
  await controlled(page);
  await keepOldRelease(page);
  await page.reload();
  await expect(home(page)).toBeVisible();
  const kept = () =>
    page.evaluate(async () => ({
      shell: (await (await caches.match("/", { cacheName: "app-shell" }))?.text())?.match(/\/assets\/index-[^"]+\.js/)?.[0],
      assets: (await (await caches.open("app-assets")).keys()).map((r) => new URL(r.url).pathname),
    }));
  await expect.poll(async () => (await kept()).shell).toMatch(/^\/assets\/index-(?!old)/);
  const { shell, assets } = await kept();
  expect(assets).toContain(shell);
  expect(assets).not.toContain("/assets/index-old.js");
  expect(assets).not.toContain("/assets/font-old.woff2");
});

// A cache that can't be written (the disk full) costs only the keeping: the page and its scripts still come from the
// network, never the last release's kept page.
test("a full cache doesn't hold the app back", async ({ page, context, account: _, phone }) => {
  test.skip(phone, "Playwright reaches service workers in Chromium only");
  await controlled(page);
  await keepOldRelease(page);
  await page.evaluate(() => caches.delete("app-assets"));
  const [worker] = context.serviceWorkers();
  await worker.evaluate(() => {
    Cache.prototype.put = () => Promise.reject(new DOMException("full", "QuotaExceededError"));
  });
  await page.reload();
  await expect(home(page)).toBeVisible();
});

// A deploy stops the server for a moment: the proxy's 502, or a page that doesn't come, gives way to the kept page.
test("a deploy's errors and waits open the kept page", async ({ page, context, account: _, phone }) => {
  test.skip(phone, "Playwright routes service workers' requests in Chromium only");
  await controlled(page);
  const isPage = (route: Route) => new URL(route.request().url()).pathname === "/";
  await context.route("**/*", (route) => (isPage(route) ? route.fulfill({ status: 502, body: "Bad gateway" }) : route.fallback()));
  await page.reload();
  await expect(home(page)).toBeVisible();
  await context.unrouteAll();
  await context.route("**/*", (route) => (isPage(route) ? undefined : route.fallback())); // never answered
  const at = Date.now();
  await page.reload();
  await expect(home(page)).toBeVisible();
  expect(Date.now() - at, "the kept page after the sw.js wait").toBeGreaterThanOrEqual(4000);
  await context.unrouteAll({ behavior: "ignoreErrors" });
});

// / is the home page to the signed out: the worker never keeps it as the app's page, and what a worker from before the
// home page kept of it goes with the update.
test("the home page never becomes the app's kept page", async ({ page, context }) => {
  await page.goto("/");
  await expect(homepage(page)).toBeVisible();
  // The last worker's caches, after it kept the home page as the app's; then the update.
  await page.evaluate(async () => {
    await (await caches.open("shell")).put("/", await fetch("/"));
    await (await caches.open("assets")).put("/assets/home-old.css", new Response("", { headers: { "Content-Type": "text/css" } }));
    await navigator.serviceWorker.register("/sw.js");
    await navigator.serviceWorker.ready;
  });
  await expect.poll(() => page.evaluate(async () => (await caches.keys()).sort())).toEqual(["app-assets", "app-shell"]);
  await expect.poll(() => page.evaluate(() => navigator.serviceWorker.controller !== null)).toBe(true);

  // Online, the home page again, through the worker; with no signal, the app, which says so.
  const kept = () => page.evaluate(async () => (await (await caches.match("/", { cacheName: "app-shell" }))!.text()).includes('id="root"'));
  await page.reload();
  await expect(homepage(page)).toBeVisible();
  expect(await kept()).toBe(true);
  await context.setOffline(true);
  await page.reload();
  await expect(page.getByRole("status").getByText("You're offline. kipitchat opens when the connection is back.")).toBeVisible();
  await context.setOffline(false);
  await expect(page.getByRole("heading", { name: "Sign in", exact: true })).toBeVisible();
});

/** A tap on a notification leading to url, as the worker gets it; Playwright can't tap one. Only a real tap may focus a
 * window, or open one: those are faked. Resolves to the addresses it opened windows at. */
async function tapNotification(context: BrowserContext, url: string) {
  const [worker] = context.serviceWorkers();
  return worker.evaluate(async (url) => {
    const scope = self as unknown as { clients: { openWindow: unknown }; WindowClient: { prototype: { focus: unknown } } };
    const opened: string[] = [];
    scope.WindowClient.prototype.focus = async function (this: unknown) {
      return this;
    };
    scope.clients.openWindow = async (to: string) => void opened.push(to);
    let done: Promise<unknown> | undefined;
    const tap = Object.assign(new Event("notificationclick"), {
      notification: { close: () => {}, data: { url } },
      waitUntil: (p: Promise<unknown>) => (done = p),
    });
    self.dispatchEvent(tap);
    await done;
    return opened;
  }, url);
}
const marked = (page: Page) => page.evaluate(() => (window as unknown as { marked?: boolean }).marked === true);
const mark = (page: Page) => page.evaluate(() => void ((window as unknown as { marked?: boolean }).marked = true));

// A page load would end the call one is in. A page from before this one's messages, or the signed out's home page, says
// nothing back: it loads the address, as it did.
test("a tap on a notification opens its channel in the open app, without a page load", async ({ page, context, account: _, bo, phone }) => {
  test.skip(phone, "Playwright reaches service workers in Chromium only");
  const { id, general } = await orchard(page, bo);
  await controlled(page);
  await mark(page);
  expect(await tapNotification(context, `/c/${id}/${general}`)).toEqual([]);
  await expect(page.getByRole("heading", { name: "general", level: 2 })).toBeVisible();
  expect(new URL(page.url()).pathname).toBe(`/c/${id}/${general}`);
  expect(await marked(page), "the same page").toBe(true);

  await page.addInitScript(() => navigator.serviceWorker.addEventListener("message", (e) => e.stopImmediatePropagation()));
  await page.goto("/");
  await expect(home(page)).toBeVisible();
  await mark(page);
  await tapNotification(context, `/c/${id}/${general}`);
  await expect(page.getByRole("heading", { name: "general", level: 2 })).toBeVisible();
  expect(await marked(page), "a page loaded").toBe(false);
});

test("a tap on a notification opens the app when it isn't", async ({ page, context, account: _, baseURL, phone }) => {
  test.skip(phone, "Playwright reaches service workers in Chromium only");
  await controlled(page);
  await page.goto("about:blank");
  expect(await tapNotification(context, "/d/x")).toEqual([`${baseURL}/d/x`]);
  expect(await tapNotification(context, "https://elsewhere.test/")).toEqual([]);
});
