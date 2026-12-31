import type { Page } from "@playwright/test";

import { expect, openActions, openSettings, PASSWORD, test } from "./fixtures";

/** A community of page's with other (as a member) in it, both on its #general; returns its id. */
async function together(page: Page, other: Page): Promise<string> {
  const c = await (await page.request.post("/api/communities", { data: { name: "Garden" } })).json();
  const { channels } = await (await page.request.get(`/api/communities/${c.id}`)).json();
  const { code } = await (await page.request.post(`/api/communities/${c.id}/invites`, { data: {} })).json();
  expect((await other.request.post(`/api/invites/${code}`)).ok(), "join").toBeTruthy();
  for (const p of [page, other]) {
    await p.goto(`/c/${c.id}/${channels[0].id}`);
    await expect(p.getByRole("heading", { name: "general", level: 2 })).toBeVisible();
  }
  return c.id;
}

const composer = (page: Page) => page.getByRole("textbox", { name: "Message #general" });
const list = (page: Page) => page.getByRole("list", { name: "Messages in #general" });
const message = (page: Page, text: string) => list(page).getByRole("listitem").filter({ hasText: text });

/** Writes and sends (or saves) a message: Enter on a keyboard, the button on a phone (where Enter is a new line). */
async function say(page: Page, text: string, phone: boolean) {
  await composer(page).fill(text);
  if (phone) await page.getByRole("button", { name: /^(Send|Save)$/ }).click();
  else await composer(page).press("Enter");
  await expect(composer(page)).toHaveValue("");
}

// Ana and Bo talk in #general live: a message, a reply to it from its menu, an edit and a delete, each seen by the
// other without a reload; deleted, the message replied to says so. Bo, kicked, finds the community gone at once.
test("people talk in a channel live", async ({ page, account: _, bo, phone }) => {
  const id = await together(page, bo);
  await expect(page.getByText("No messages yet")).toBeVisible();

  await say(page, "Tomatoes are **ripe**", phone);
  await expect(message(bo, "Tomatoes are ripe")).toBeVisible();
  await expect(message(bo, "Tomatoes are ripe").getByText("ripe", { exact: true })).toHaveCSS("font-weight", "700");
  // What the others say is read out.
  await expect(bo.getByRole("status").filter({ hasText: "Ana: Tomatoes are ripe" })).toBeAttached();

  // Bo replies from the message's menu, by keyboard on a desktop; the composer takes the focus.
  const actions = bo.getByRole("button", { name: "Actions on Ana's message" });
  if (phone) await openActions(actions);
  else {
    await actions.focus();
    await bo.keyboard.press("Enter");
  }
  const reply = bo.getByRole("menuitem", { name: "Reply" });
  if (phone) await reply.click();
  else await reply.press("Enter");
  await expect(bo.getByText("Replying to Ana")).toBeVisible();
  await expect(composer(bo)).toBeFocused();
  await say(bo, "Saving seeds?", phone);
  await expect(bo.getByText("Replying to Ana")).toBeHidden();
  await expect(message(page, "Saving seeds?")).toContainText("Ana: Tomatoes are ripe");

  // Ana edits her last message: ↑ in the empty composer on a desktop, its menu on a phone.
  if (phone) {
    await openActions(page.getByRole("button", { name: "Actions on Ana's message" }));
    await page.getByRole("menuitem", { name: "Edit" }).click();
  } else await composer(page).press("ArrowUp");
  await expect(page.getByText("Editing your message")).toBeVisible();
  await expect(composer(page)).toHaveValue("Tomatoes are **ripe**");
  await say(page, "Tomatoes are ripe, take some", phone);
  await expect(message(bo, "(edited)")).toContainText("Tomatoes are ripe, take some");
  await expect(message(bo, "Saving seeds?")).toContainText("Ana: Tomatoes are ripe, take some");

  // Bo may not edit or delete Ana's message.
  await openActions(bo.getByRole("button", { name: "Actions on Ana's message" }));
  await expect(bo.getByRole("menuitem", { name: "Reply" })).toBeVisible();
  await expect(bo.getByRole("menuitem", { name: "Edit" })).toHaveCount(0);
  await expect(bo.getByRole("menuitem", { name: "Delete" })).toHaveCount(0);
  await bo.keyboard.press("Escape");

  await openActions(page.getByRole("button", { name: "Actions on Ana's message" }));
  await page.getByRole("menuitem", { name: "Delete" }).click();
  await page.getByRole("alertdialog", { name: "Delete this message?" }).getByRole("button", { name: "Delete" }).click();
  await expect(composer(page)).toBeFocused();
  await expect(message(bo, "take some")).toHaveCount(0);
  await expect(message(bo, "Saving seeds?")).toContainText("The message replied to was deleted");

  // Kicked, Bo is told, and the rail drops it, without a reload.
  const kicked = await page.request.delete(`/api/communities/${id}/members/${(await (await bo.request.get("/api/auth/state")).json()).user.id}`);
  expect(kicked.ok(), "kick").toBeTruthy();
  await expect(bo.getByRole("heading", { name: "You're no longer in Garden" })).toBeAttached();
  await expect(bo.getByRole("navigation", { name: "Main", exact: true }).getByRole("link", { name: "Garden" })).toHaveCount(0);
});

/** Holds what page sends until let go: true lets it through, false has the server take it and its answer lost. */
async function hold(page: Page) {
  let letGo = (_: boolean) => {};
  const answer = new Promise<boolean>((resolve) => (letGo = resolve));
  await page.route(
    (url) => url.pathname.endsWith("/messages"),
    async (route) => {
      if (route.request().method() !== "POST") return route.fallback();
      if (await answer) return route.continue();
      await route.fetch();
      await route.fulfill({ status: 502, body: "" });
    },
  );
  return letGo;
}
const send = (page: Page) => page.getByRole("button", { name: "Send", exact: true });

test.describe("a send held", () => {
  // WebKit gives a request to the page's routes only when no service worker stands in between.
  test.use({ serviceWorkers: "block" });

  // Ana sends a message on a slow line and goes on with the next one, picking a message to edit meanwhile: neither is lost.
  test("what is typed while a message goes stays", async ({ page, account: _, bo, phone }) => {
    await together(page, bo);
    await say(page, "Tomatoes are ripe", phone);
    const letGo = await hold(page);
    await composer(page).fill("one");
    await send(page).click();
    await expect(composer(page)).toHaveValue("");
    await composer(page).fill("two");
    await openActions(page.getByRole("button", { name: "Actions on Ana's message" }));
    await page.getByRole("menuitem", { name: "Edit" }).click();
    await composer(page).fill("Tomatoes are red");
    letGo(true);
    await expect(message(bo, "one")).toBeVisible();
    await expect(page.getByRole("button", { name: "Save" })).toBeEnabled();
    await expect(composer(page)).toHaveValue("Tomatoes are red");
    await page.getByRole("button", { name: "Save" }).click();
    await expect(message(bo, "Tomatoes are red")).toBeVisible();
    await expect(composer(page)).toHaveValue("two");
  });

  // The server took it but its answer is lost: the text comes back, even to who left the channel, and sent again it is
  // the same message.
  test("a message that failed comes back, and goes once", async ({ page, account: _, bo, phone }) => {
    await together(page, bo);
    const letGo = await hold(page);
    await composer(page).fill("only once");
    await send(page).click();
    await expect(composer(page)).toHaveValue("");
    const channel = page.url();
    await page.getByRole("link", { name: phone ? "Back to channels" : "Community settings" }).click();
    letGo(false);
    await expect(page.getByText("Couldn't send the message")).toBeVisible();
    await page.goBack();
    await expect(page).toHaveURL(channel);
    await expect(composer(page)).toHaveValue("only once");
    await page.unrouteAll();
    await expect(page.getByText("Couldn't send the message")).toBeHidden();
    await send(page).click();
    await expect(page.getByPlaceholder("Sending…")).toHaveCount(0);
    await say(page, "and then this", phone); // had it been posted twice, both would be there by now
    await expect(message(bo, "and then this")).toBeVisible();
    await expect(message(bo, "only once")).toHaveCount(1);
  });
});

// A draft, its picture with it, waits through an edit given up or saved, and another page; signed out, it is gone.
test("a draft stays until sent or signed out", async ({ page, account, bo, phone }) => {
  await together(page, bo);
  await say(page, "Tomatoes are ripe", phone);
  const chosen = page.getByRole("img", { name: "Picture to send" });
  const chooser = page.waitForEvent("filechooser");
  await page.getByRole("button", { name: "Add a picture" }).click();
  await (await chooser).setFiles("public/icon-192.png");
  await composer(page).fill("and the basil");
  const edit = async () => {
    await openActions(page.getByRole("button", { name: "Actions on Ana's message" }));
    await page.getByRole("menuitem", { name: "Edit" }).click();
    await expect(composer(page)).toHaveValue("Tomatoes are ripe");
    await expect(chosen).toBeHidden();
  };
  await edit();
  await composer(page).press("Escape");
  await expect(composer(page)).toHaveValue("and the basil");
  await edit();
  await page.getByRole("button", { name: "Save" }).click();
  await expect(composer(page)).toHaveValue("and the basil");
  await expect(chosen).toBeVisible();

  const channel = new URL(page.url()).pathname;
  const away = page.getByRole("link", { name: phone ? "Back to channels" : "Community settings" });
  await away.click();
  await expect(composer(page)).toHaveCount(0);
  await page.goBack();
  await expect(composer(page)).toHaveValue("and the basil");
  await expect(chosen).toBeVisible();

  // The page isn't loaded again in between, which would forget it anyway.
  await page.evaluate(() => Object.assign(window, { stayed: true }));
  await away.click();
  await openSettings(page);
  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Sign in", exact: true })).toBeVisible();
  await page.getByLabel("Email").fill(account.email);
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page.getByRole("heading", { name: "Account", level: 1 })).toBeVisible();
  await page.goBack();
  await expect(page.getByRole("heading", { name: "Account", level: 1 })).toHaveCount(0);
  await page.goBack();
  await expect(page).toHaveURL(channel);
  await expect(composer(page)).toHaveValue("");
  await expect(chosen).toHaveCount(0);
  expect(await page.evaluate(() => "stayed" in window)).toBe(true);
});

// A link is a link, other markup stays text, a script in a message is shown, never run, and a link says where it goes.
test("messages render their markdown safely", async ({ page, account: _, bo, phone }) => {
  await together(page, bo);
  await say(page, "see https://example.com/a. and [x](javascript:alert(1)) <img src=x onerror=alert(1)>", phone);
  const m = message(bo, "see");
  await expect(m.getByRole("link", { name: "https://example.com/a" })).toHaveAttribute("href", "https://example.com/a");
  await expect(m.getByRole("link")).toHaveCount(1);
  await expect(m).toContainText("<img src=x onerror=alert(1)>");
  await expect(m.getByRole("img")).toHaveCount(0);
  // A link whose text isn't its address says where it goes.
  await say(page, "[your bank](https://evil.example/login)", phone);
  await expect(message(bo, "your bank").getByRole("link", { name: "your bank (evil.example)" })).toBeVisible();
});

/** The vertical middle of what locator shows. */
async function middle(l: ReturnType<Page["getByText"]>) {
  const b = (await l.boundingBox())!;
  return b.y + b.height / 2;
}

// Each message's actions button sits on its own first line: the author's name on the day's first message (never on
// the date line above it), the text on a message under the same header, the name again on a reply (never on its
// quote). A phone shows none.
test("the actions button sits on the message's first line", async ({ page, account: _, bo, phone }) => {
  test.skip(phone, "holding the message opens its menu (toolbar.e2e.ts)");
  await together(page, bo);
  await say(page, "Tomatoes are ripe", phone);
  await say(page, "and the basil too", phone);
  await openActions(bo.getByRole("button", { name: "Actions on Ana's message at", exact: false }).first());
  await bo.getByRole("menuitem", { name: "Reply" }).click();
  await say(bo, "Saving seeds?", phone);

  const day = page.getByText(new Date().toLocaleDateString("en-US", { dateStyle: "full" }));
  const first = page.getByRole("button", { name: /^Actions on Ana's message at .*: Tomatoes are ripe$/ });
  const textBox = (await list(page).getByRole("listitem").filter({ hasNotText: "Saving" }).getByText("Tomatoes are ripe").boundingBox())!;
  const dayBox = (await day.boundingBox())!;
  expect(await middle(first)).toBeLessThan(textBox.y);
  expect((await first.boundingBox())!.y).toBeGreaterThan(dayBox.y + dayBox.height);

  const next = page.getByRole("button", { name: /^Actions on Ana's message at .*: and the basil too$/ });
  const text = page.getByText("and the basil too");
  expect(Math.abs((await middle(next)) - (await middle(text)))).toBeLessThan(4);

  const reply = page.getByRole("button", { name: /^Actions on Bo's message at .*: Saving seeds\?$/ });
  const quote = page.getByRole("button", { name: "In reply to Ana: Tomatoes are ripe" });
  const quoteBox = (await quote.boundingBox())!;
  expect(await middle(reply)).toBeGreaterThan(quoteBox.y + quoteBox.height);
  expect(await middle(reply)).toBeLessThan((await page.getByText("Saving seeds?", { exact: true }).boundingBox())!.y);
});

// A message under its author's first has its time in the left gutter, whole even on a narrow phone, whatever the
// clock says.
test("the gutter time shows whole", async ({ page, account: _, bo }) => {
  await together(page, bo);
  const channel = new URL(page.url()).pathname.split("/").at(-1)!;
  for (const body of ["First word", "Second word"])
    expect((await page.request.post(`/api/channels/${channel}/messages`, { data: { nonce: crypto.randomUUID(), body } })).status()).toBe(201);
  await bo.setViewportSize({ width: 375, height: 700 });
  const second = list(bo).getByRole("listitem").filter({ hasText: "Second word" });
  const time = second.getByText(/^\d{1,2}:\d{2}(\s?[AP]M)?$/);
  await expect(time).toBeAttached();
  for (const text of ["12:34 PM", "23:59"]) {
    await time.evaluate((el, text) => (el.textContent = text), text);
    expect(await time.evaluate((el) => el.scrollWidth <= el.clientWidth), `${text} cut`).toBe(true);
    const box = (await time.boundingBox())!;
    expect(box.x, text).toBeGreaterThanOrEqual((await second.boundingBox())!.x);
    expect(box.x + box.width, text).toBeLessThanOrEqual((await second.getByText("Second word").boundingBox())!.x);
  }
});

// A reply's quote shows the message it replies to: a tap scrolls there and takes the focus to it.
test("a reply's quote leads to the message replied to", async ({ page, account: _, bo }) => {
  const id = await together(page, bo);
  const channel = new URL(page.url()).pathname.split("/").at(-1)!;
  const post = async (body: string, reply_to?: string) =>
    (await (await page.request.post(`/api/channels/${channel}/messages`, { data: { nonce: crypto.randomUUID(), body, reply_to } })).json()).id;
  const first = await post("The very first word");
  // tall messages between them, not many: sends are limited to 5 per 5 s in a channel
  for (let i = 0; i < 3; i++) await post(Array.from({ length: 40 }, (_, j) => `line ${j}`).join("\n"));
  await post("Back to the start", first);
  await page.goto(`/c/${id}/${channel}`);
  const original = list(page).getByRole("listitem").filter({ hasText: "The very first word" }).filter({ hasNotText: "Back to the start" });
  await expect(original).not.toBeInViewport();
  await page.getByRole("button", { name: "In reply to Ana: The very first word" }).click();
  await expect(original).toBeFocused();
  await expect(original).toBeInViewport();
});

// The message replied to, near the end: a tap on the quote scrolls the list alone, not the page around it.
test("a reply's quote leaves the page in place", async ({ page, account: _, bo }) => {
  const id = await together(page, bo);
  const channel = new URL(page.url()).pathname.split("/").at(-1)!;
  const post = async (body: string, reply_to?: string) =>
    (await (await page.request.post(`/api/channels/${channel}/messages`, { data: { nonce: crypto.randomUUID(), body, reply_to } })).json()).id;
  for (let i = 0; i < 3; i++) await post(Array.from({ length: 40 }, (_, j) => `line ${j}`).join("\n"));
  await post("Just before", await post("Near the end"));
  await page.emulateMedia({ reducedMotion: "reduce" }); // scrolls at once
  await page.goto(`/c/${id}/${channel}`);
  await page.getByRole("button", { name: "In reply to Ana: Near the end" }).click();
  await expect(message(page, "Near the end").filter({ hasNotText: "Just before" })).toBeFocused();
  await expect(page.getByRole("heading", { name: "general", level: 2 })).toBeInViewport();
});

/** Fails the test if page ever calls the GIF provider (the fake KLIPY): only the server may. */
function neverCallsTheProvider(page: Page) {
  page.on("request", (r) => expect(new URL(r.url()).port, `the browser called ${r.url()}`).not.toBe(String(Number(new URL(page.url() || "http://localhost:8097").port) - 5300)));
}

// Ana opens the GIF picker: trending first, then what she types, found once she pauses; she goes to one by keyboard
// (a tap on a phone) and sends it. Bo sees it at once, at its aspect ratio, from the server: neither browser ever
// calls the provider.
test("people send GIFs from the picker", async ({ page, account: _, bo, phone }) => {
  await together(page, bo);
  neverCallsTheProvider(page);
  neverCallsTheProvider(bo);
  await page.getByRole("button", { name: "Send a GIF" }).click();
  const picker = page.getByRole("dialog", { name: "GIFs" });
  await expect(picker.getByRole("list", { name: "Trending GIFs" }).getByRole("button")).toHaveCount(3);
  await expect(picker.getByRole("searchbox", { name: "Search KLIPY" })).toBeFocused();
  await expect(picker.getByText("Powered by KLIPY")).toBeVisible();
  if (phone)
    // as wide as the screen but for equal gutters, once it has zoomed in
    await expect(async () => {
      const box = (await picker.boundingBox())!;
      const right = page.viewportSize()!.width - box.x - box.width;
      expect(box.x).toBeGreaterThanOrEqual(4);
      expect(Math.abs(box.x - right)).toBeLessThanOrEqual(1);
    }).toPass();
  await picker.getByRole("searchbox", { name: "Search KLIPY" }).fill("parrot");
  const results = picker.getByRole("list", { name: "GIFs for parrot" });
  await expect(results.getByRole("button")).toHaveCount(1);
  if (phone) await results.getByRole("button", { name: "Party parrot" }).click();
  else {
    await page.keyboard.press("ArrowDown");
    await expect(results.getByRole("button", { name: "Party parrot" })).toBeFocused();
    await page.keyboard.press("Enter");
  }
  await expect(picker).toBeHidden();

  const gif = list(bo).getByRole("img", { name: "Party parrot" });
  await expect(gif).toBeVisible();
  await expect(gif).toHaveAttribute("src", "/api/gifs/party-parrot/md.webp");
  const box = (await gif.boundingBox())!;
  expect(box.height).toBeLessThanOrEqual(300);
  expect(box.width / box.height).toBeCloseTo(280 / 498, 1);
  // A GIF has no text to edit.
  await openActions(page.getByRole("button", { name: /^Actions on Ana's message at .*: Party parrot$/ }));
  await expect(page.getByRole("menuitem", { name: "Reply" })).toBeVisible();
  await expect(page.getByRole("menuitem", { name: "Edit" })).toHaveCount(0);
});

// Tab from the search box always reaches the GIFs: after Ana went to the third trending one, a search finding one GIF
// still takes her to it.
test("the GIFs stay in reach of Tab", async ({ page, account: _, bo }) => {
  await together(page, bo);
  await page.getByRole("button", { name: "Send a GIF" }).click();
  const picker = page.getByRole("dialog", { name: "GIFs" });
  const search = picker.getByRole("searchbox", { name: "Search KLIPY" });
  await expect(picker.getByRole("list", { name: "Trending GIFs" }).getByRole("button")).toHaveCount(3);
  await search.press("ArrowDown");
  await page.keyboard.press("ArrowRight");
  await page.keyboard.press("ArrowRight");
  await expect(picker.getByRole("button", { name: "Party parrot" })).toBeFocused();
  await search.fill("dog");
  const results = picker.getByRole("list", { name: "GIFs for dog" });
  await expect(results.getByRole("button")).toHaveCount(1);
  await search.press("Tab");
  await expect(results.getByRole("button", { name: "Waving dog" })).toBeFocused();
});

// With reduced motion asked for, a GIF shows its first frame, and plays from a tap.
test("GIFs keep still for reduced motion", async ({ page, account: _, bo }) => {
  await together(page, bo);
  const channel = new URL(page.url()).pathname.split("/").at(-1)!;
  const res = await page.request.post(`/api/channels/${channel}/messages`, { data: { nonce: crypto.randomUUID(), gif: "dancing-cat" } });
  expect(res.status(), "send").toBe(201);
  await bo.emulateMedia({ reducedMotion: "reduce" });
  await bo.reload();
  const play = list(bo).getByRole("button", { name: "Play Dancing cat" });
  await expect(play.getByRole("img")).toHaveAttribute("src", "/api/gifs/dancing-cat/md.jpg");
  await play.click();
  await expect(play).toHaveAttribute("aria-pressed", "true");
  await expect(play.getByRole("img")).toHaveAttribute("src", "/api/gifs/dancing-cat/md.webp");
});

// A GIF whose file doesn't come says so in its place, at its size.
test("an unavailable GIF says so", async ({ page, account: _, bo }) => {
  await together(page, bo);
  const channel = new URL(page.url()).pathname.split("/").at(-1)!;
  const res = await page.request.post(`/api/channels/${channel}/messages`, { data: { nonce: crypto.randomUUID(), gif: "lost-owl" } });
  expect(res.status(), "send").toBe(201);
  const gone = list(bo).getByText("GIF unavailable: Lost owl");
  await expect(gone).toBeVisible();
  const box = (await gone.boundingBox())!;
  // the GIF's size, 300 × 300, narrowed to the column on a phone
  expect(box.width).toBeGreaterThan(290);
  expect(box.width).toBeLessThanOrEqual(300);
  expect(box.height).toBeCloseTo(box.width, 0);
});
