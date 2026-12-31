import { expect, test, type Page } from "@playwright/test";

let errors: string[];
let away: string[];
test.beforeEach(({ page, baseURL }) => {
  errors = [];
  away = [];
  page.on("pageerror", (e) => errors.push(e.message));
  page.on("request", (r) => {
    if (/^(http|ws)/.test(r.url()) && !r.url().startsWith(new URL(baseURL!).origin)) away.push(r.url());
  });
});
test.afterEach(() => {
  expect(errors, "uncaught errors in the page").toEqual([]);
  expect(away, "requests leaving for another site").toEqual([]);
});

const messages = (page: Page, channel: string) => page.getByRole("list", { name: `Messages in #${channel}` });

async function open(page: Page) {
  await page.goto("?lang=en");
  await expect(messages(page, "this-tuesday")).toBeVisible({ timeout: 30_000 });
}

/** The channel list: beside the channel, or on phones a step back from it. */
async function channels(page: Page) {
  const back = page.getByRole("link", { name: "Back to channels" });
  if (await back.isVisible()) await back.click();
}

test("opens on a club's channel with people in it, in the language asked for", async ({ page }) => {
  await page.goto("?lang=fr");
  const list = page.getByRole("list", { name: "Messages de #ce-mardi" });
  await expect(list.getByText("tu apportes le câble HDMI, cette fois ?")).toBeVisible({ timeout: 30_000 });
  await expect(page.getByText("des gens inventés, qui répondent par script")).toBeVisible();
  // The poster, which the service worker hands over.
  await expect.poll(() => list.getByRole("img", { name: "Image de Mei" }).evaluate((img: HTMLImageElement) => img.naturalWidth)).toBe(900);
});

test("shows how far it is while it downloads, and says when it can't start", async ({ page, browserName }) => {
  test.skip(browserName === "webkit", "Playwright can't hold a worker's request in WebKit");
  await page.route("**/server-*.bin", (route) => route.abort());
  await page.goto("?lang=en");
  await expect(page.getByText("The demo couldn't start")).toBeVisible();
  await expect(page.getByRole("progressbar")).toBeHidden();
  await page.unroute("**/server-*.bin");
  let release = () => {};
  const held = new Promise<void>((resolve) => (release = resolve));
  await page.route("**/server-*.bin", async (route) => {
    await held;
    await route.continue();
  });
  await page.goto("?lang=en");
  await expect(page.getByText("Getting the demo ready…")).toBeVisible();
  await expect(page.getByRole("progressbar")).toBeVisible();
  release();
  await expect(messages(page, "this-tuesday")).toBeVisible({ timeout: 30_000 });
});

test("a member types, reacts and answers what is written, live", async ({ page }) => {
  await open(page);
  await page.getByRole("textbox", { name: "Message #this-tuesday" }).fill("@Nadia the cheese thing, yes");
  await page.getByRole("button", { name: "Send" }).click();
  await expect(page.getByText(/^Nadia.* typing/)).toBeVisible();
  const list = messages(page, "this-tuesday");
  await expect(list.getByRole("listitem").filter({ hasText: "Best line in my whole script" })).toBeVisible();
  await expect(list.getByRole("listitem").filter({ hasText: /^(?!.*script).*the cheese thing, yes/ }).getByRole("button", { name: "from Nadia" })).toBeVisible();
});

test("weeks of messages are searched, a file downloads, and calls say they aren't in the demo", async ({ page }) => {
  await open(page);
  await page.getByRole("button", { name: "Search messages" }).click();
  const sheet = page.getByRole("dialog", { name: /^Search in / });
  await sheet.getByRole("searchbox", { name: "Words to find" }).fill("running times");
  await sheet.getByRole("button", { name: "Search", exact: true }).click();
  await sheet.getByRole("list", { name: "Messages found" }).getByRole("button").click();
  const download = page.waitForEvent("download");
  await messages(page, "general").getByRole("link", { name: /^Download programme.txt/ }).click();
  expect((await download).suggestedFilename()).toBe("programme.txt");
  expect(await (await download).failure()).toBeNull();

  await channels(page);
  await expect(page.getByRole("list", { name: "In Foyer" }).getByRole("listitem", { name: "Inès" })).toBeVisible();
  await page.getByRole("button", { name: "Join Foyer" }).click();
  await expect(page.getByRole("alert").getByText("No calls in the demo")).toBeVisible();
});

test("an address of the app opens after a first visit, one of the visit before opens the club", async ({ page }) => {
  test.slow(); // the demo starts three times
  await open(page);
  await page.goto("settings");
  await expect(page.getByText("Not in the demo: a real kipitchat server sends them.")).toBeVisible({ timeout: 30_000 });
  await expect(page.getByText("Not in the demo: a passkey would stay")).toBeVisible();
  await expect(page.getByRole("button", { name: "Add a passkey" })).toBeDisabled();
  await page.goto("c/01ARZ3NDEKTSV4RRFFQ69G5FAV");
  await expect(messages(page, "this-tuesday")).toBeVisible({ timeout: 30_000 });
});
