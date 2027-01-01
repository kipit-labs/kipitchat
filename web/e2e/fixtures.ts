import { readFileSync } from "node:fs";
import { readFile } from "node:fs/promises";
import { test as base, expect, request, type APIRequestContext, type Browser, type BrowserContext, type Locator, type Page } from "@playwright/test";

import { MAIL_APP, MAILBOX, SETUP_TOKEN } from "../playwright.config";
import { totp } from "./totp";

export { expect };

export const PASSWORD = "correct horse battery";
export const ADMIN = "admin@e2e.test";
/** The admin's session, made once by setup.e2e.ts with its authenticator app; its secret is beside it. */
export const ADMIN_STATE = "e2e-auth/admin.json";

// Every uncaught error in a page fails the test that caused it. Except one: WebKit reports each request still in
// flight when a test navigates away (page.goto) as "… due to access control checks", same-origin ones included.
// shortcut: matched by message; revisit if a Playwright or WebKit update changes the wording.
const cancelledByNavigation = /due to access control checks\.$/;

/**
 * The admin's API session, setup's: no sign-in per test. Admin routes want the second factor passed within the last
 * minutes; past that, it passes again. Every test shares the session, so a code another test just used (code_used)
 * passed it too.
 */
export async function adminAPI(baseURL: string | undefined): Promise<APIRequestContext> {
  const api = await request.newContext({ baseURL, storageState: ADMIN_STATE });
  const { adminAccess } = await (await api.get("/api/auth/state")).json();
  if (adminAccess) await api.post("/api/me/mfa", { data: { code: totp(readFileSync(`${ADMIN_STATE}.secret`, "utf8")) } });
  return api;
}

/** Where setup.e2e.ts says what it seeded: the community, an invite to it, and its channels by name. */
export const ARCHIVE = "e2e-auth/archive.json";
export type Archive = { id: string; code: string; general: string; plums: string; apples: string };
export const ARCHIVED = 10_000;

/** An invite link, the way the admin shares it: its token is in the hash. */
export async function inviteLink(baseURL: string | undefined, email: string): Promise<string> {
  const api = await adminAPI(baseURL);
  const res = await api.post("/api/admin/invites", { data: { email, send: false } });
  expect(res.ok(), "invite").toBeTruthy();
  const url = new URL((await res.json()).link);
  await api.dispose();
  return url.pathname + url.search + url.hash;
}

type Account = { email: string; name: string };

type Fixtures = {
  /** A fresh account, joined through an invite link in the UI and signed in on page. */
  account: Account;
  /** The admin, signed in on its own page in its own browser context. */
  admin: Page;
  /** A second fresh account, Bo, signed in on its own page in its own browser context. */
  bo: Page;
  /** A fresh person of the fake kipitid, signed in on a page in a browser context of its own. */
  fromKipitid: (name: string, options?: { picture?: boolean }) => Promise<Page>;
  /** Whether the project runs at phone size. */
  phone: boolean;
};

export const test = base.extend<Fixtures & { errors: string[] }>({
  // Each test signs in from an address of its own: failed sign-ins count per address, and signing in doesn't clear
  // them, so the suite's wrong passwords would add up to the limit.
  extraHTTPHeaders: async ({}, use) => use({ "X-Real-IP": `10.${[...crypto.getRandomValues(new Uint8Array(3))].join(".")}` }),
  errors: async ({}, use) => {
    const errors: string[] = [];
    await use(errors);
    expect(errors, "uncaught errors in the page").toEqual([]);
  },
  context: async ({ context }, use) => {
    await offline(context);
    await use(context);
  },
  page: async ({ page, errors }, use) => {
    watch(page, errors);
    await use(page);
  },
  admin: async ({ browser, baseURL, errors, isMobile }, use) => {
    // The session as adminAPI leaves it: its second factor passed.
    await (await adminAPI(baseURL)).dispose();
    const page = await newPage(browser, baseURL, errors, isMobile, ADMIN_STATE);
    await use(page);
    await page.context().close();
  },
  bo: async ({ browser, baseURL, errors, isMobile }, use) => {
    const page = await newPage(browser, baseURL, errors, isMobile);
    await join(page, baseURL, "Bo");
    await use(page);
    await page.context().close();
  },
  fromKipitid: async ({ browser, baseURL, errors, isMobile }, use) => {
    const pages: Page[] = [];
    await use(async (name, options) => {
      const page = await newPage(browser, baseURL, errors, isMobile);
      pages.push(page);
      await page.goto("/login");
      await signInAtProvider(page, `e2e-${crypto.randomUUID()}@e2e.test`, { name, ...options });
      await expect(home(page)).toBeVisible();
      return page;
    });
    for (const page of pages) await page.context().close();
  },
  phone: async ({ isMobile }, use) => use(isMobile),
  account: async ({ page, baseURL }, use) => {
    await use(await join(page, baseURL, "Ana"));
  },
});

/** A page in a browser context of its own, the size of the project's. */
async function newPage(browser: Browser, baseURL: string | undefined, errors: string[], isMobile: boolean, storageState?: string): Promise<Page> {
  const context = await browser.newContext({ baseURL, isMobile, viewport: isMobile ? { width: 390, height: 844 } : undefined, storageState });
  await offline(context);
  const page = await context.newPage();
  watch(page, errors);
  return page;
}

// Tests stay offline: kipitchat calls no outside service, and nothing may start to.
export async function offline(context: BrowserContext) {
  await context.route(
    (url) => url.hostname !== "localhost",
    (route) => route.fulfill({ status: 404, body: "" }),
  );
}

function watch(page: Page, errors: string[]) {
  page.on("pageerror", (e) => {
    if (!cancelledByNavigation.test(e.message)) errors.push(e.message);
  });
}

/** Joins with a fresh account through an invite link, signed in on page. */
async function join(page: Page, baseURL: string | undefined, name: string): Promise<Account> {
  const email = `e2e-${crypto.randomUUID()}@e2e.test`;
  await page.goto(await inviteLink(baseURL, email));
  await page.getByLabel("Name").fill(name);
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(home(page)).toBeVisible();
  return { email, name };
}

/** The signed-in app's first screen: your private conversations. */
export const home = (page: Page) => page.getByRole("heading", { name: "Messages", level: 1 });

/** Makes the people of two of fromKipitid's pages friends, without going through the pages. */
export async function befriend(a: Page, b: Page) {
  const id = async (p: Page): Promise<string> => (await (await p.request.get("/api/auth/state")).json()).user.id;
  for (const [from, to] of [[a, b], [b, a]]) expect((await from.request.put(`/api/social/friends/${await id(to)}`)).ok(), "befriend").toBeTruthy();
}

/** A community "Orchard" of page's with other in it; returns its id and its #general's. */
export async function orchard(page: Page, other: Page, server = ""): Promise<{ id: string; general: string }> {
  const c = await (await page.request.post(`${server}/api/communities`, { data: { name: "Orchard" } })).json();
  const { channels } = await (await page.request.get(`${server}/api/communities/${c.id}`)).json();
  const { code } = await (await page.request.post(`${server}/api/communities/${c.id}/invites`, { data: {} })).json();
  expect((await other.request.post(`${server}/api/invites/${code}`)).ok(), "join").toBeTruthy();
  return { id: c.id, general: channels[0].id };
}

/** who says body in channel, through the API. */
export async function say(who: Page, channel: string, body: string) {
  const res = await who.request.post(`/api/channels/${channel}/messages`, { data: { nonce: crypto.randomUUID(), body } });
  expect(res.ok(), "send").toBeTruthy();
}

/** Picks what from the composer's + menu. */
export async function add(page: Page, what: string) {
  await page.getByRole("button", { name: "Add", exact: true }).click();
  await page.getByRole("menuitem", { name: what }).click();
}

/** A finger held on what: at its middle, on whatever shows there. Returns what ends it: lifted, or taken for a scroll. */
export async function hold(what: Locator): Promise<(as?: "pointerup" | "pointercancel") => Promise<void>> {
  await what.scrollIntoViewIfNeeded();
  // The element itself: a menu that opens hides the page from the roles tests find by.
  const pressed = await what.evaluateHandle((el) => {
    const { x, y, width, height } = el.getBoundingClientRect();
    return document.elementFromPoint(x + width / 2, y + height / 2)!;
  });
  const send = (type: string) =>
    pressed.evaluate((el, type) => el.dispatchEvent(new PointerEvent(type, { pointerId: 7, pointerType: "touch", isPrimary: true, bubbles: true, cancelable: true })), type);
  await send("pointerdown");
  return (as = "pointerup") => send(as).then(() => pressed.dispose());
}

/** Opens a message's menu from its actions button; on a phone, where that one is for screen readers, by holding the message. */
export async function openActions(button: Locator) {
  const page = button.page();
  if (!(await page.evaluate(() => matchMedia("(pointer: coarse)").matches))) return button.click();
  const lift = await hold(button.locator("xpath=ancestor::li[1]"));
  await expect(page.getByRole("menu")).toBeVisible();
  await lift();
}

/** The community setup.e2e.ts made, with more messages of the admin's than a test could send: page's account joins it.
 * Every test shares it: they add to it, and change nothing. */
export async function joinArchive(...pages: Page[]): Promise<Archive> {
  const archive = JSON.parse(readFileSync(ARCHIVE, "utf8")) as Archive;
  for (const p of pages) expect((await p.request.post(`/api/invites/${archive.code}`)).ok(), "join").toBeTruthy();
  return archive;
}

/** What / is to the signed out. */
export const homepage = (page: Page) => page.getByRole("heading", { name: "Type it, or come and say it.", level: 1 });

/** The app's nav landmark: the community rail. */
export const mainNav = (page: Page) => page.getByRole("navigation", { name: "Main", exact: true });

/** Opens a page of a side menu; on phones the menu is a picker. */
export async function openTab(page: Page, name: string, menu = "Community settings") {
  if (page.viewportSize()!.width >= 768) return page.getByRole("tab", { name }).click();
  await page.getByRole("combobox", { name: menu }).click();
  await page.getByRole("option", { name }).click();
}

/** Opens the account page from the rail. */
export async function openSettings(page: Page) {
  await mainNav(page).getByRole("link", { name: "Settings" }).click();
  await expect(page.getByRole("heading", { name: "Account", level: 1 })).toBeVisible();
}

/** The sign-in page's link to the fake kipitid (e2e/oidc.mjs). */
export const provider = /^Continue with localhost:\d+$/;

/** Signs in at the fake kipitid as email, from the sign-in page. */
export async function signInAtProvider(page: Page, email: string, options: { name?: string; admin?: boolean; picture?: boolean } = {}) {
  await page.getByRole("link", { name: provider }).click();
  await expect(page.getByRole("heading", { name: "Sign in to fake kipitid" })).toBeVisible();
  await page.getByLabel("Email").fill(email);
  if (options.name) await page.getByLabel("Name").fill(options.name);
  if (options.picture) await page.getByLabel("With a picture").check();
  if (options.admin) await page.getByLabel("Admin of kipitchat").check();
  await page.getByRole("button", { name: "Sign in" }).click();
}

export const address = () => `e2e-${crypto.randomUUID()}@e2e.test`;

/** The page of the link in the last email to address, once one has come. */
export async function linkMailedTo(address: string): Promise<string> {
  // The text is quoted-printable: long lines are cut by "=", and "=" itself is "=3D".
  const text = (raw: string) => raw.replace(/=\n/g, "").replaceAll("=3D", "=");
  const link = () => readFile(`${MAILBOX}/${address}`, "utf8").then((m) => /https?:\/\/\S+/.exec(text(m))?.[0] ?? "", () => "");
  await expect.poll(link, { message: `an email to ${address}` }).not.toBe("");
  const url = new URL(await link());
  return MAIL_APP + url.pathname + url.hash;
}

/** Signs up on the server that sends email and has no kipitid; returns the address. */
export async function signUp(page: Page, name: string): Promise<string> {
  const email = address();
  // Its server's admin, made by whichever project comes first.
  const setup = await page.request.post(`${MAIL_APP}/api/auth/setup`, {
    data: { setupToken: SETUP_TOKEN, email: ADMIN, name: "Admin", password: PASSWORD },
  });
  expect([201, 400]).toContain(setup.status());
  await page.context().clearCookies();
  const signUp = await page.request.post(`${MAIL_APP}/api/auth/register`, { data: { email, name, password: PASSWORD } });
  expect(signUp.status()).toBe(202);
  await page.goto(await linkMailedTo(email));
  await page.getByRole("button", { name: "Confirm and sign in" }).click();
  await expect(home(page)).toBeVisible();
  return email;
}
