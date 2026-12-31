import type { Locator } from "@playwright/test";

import { ADMIN, expect, home, mainNav, openTab, orchard, say, signInAtProvider, test } from "./fixtures";

// From 768px the community rail, the conversations and the open one sit side by side. On phones one column at a time:
// the rail and the conversations, then any other page full screen with its way back.
test("the shell shows the columns the screen has room for", async ({ page, account: _, phone }) => {
  const conversation = page.getByRole("heading", { name: "Welcome to kipitchat", level: 2 });
  await expect(home(page)).toBeVisible();
  await expect(mainNav(page)).toBeVisible();
  await expect(page.getByText(/^Got an invite link\?/).filter({ visible: true })).toBeVisible();
  await expect(conversation).toBeVisible({ visible: !phone });

  await expect(page).toHaveTitle("kipitchat");
  await mainNav(page).getByRole("link", { name: "Settings" }).click();
  // The page swapped in takes the focus to its heading, and names the tab.
  await expect(page.getByRole("heading", { name: "Account", level: 1 })).toBeFocused();
  await expect(page).toHaveTitle("Settings");
  const back = page.getByRole("link", { name: "Back" });
  if (phone) {
    await expect(mainNav(page)).toBeHidden();
    await back.click();
    await expect(home(page)).toBeFocused();
    await expect(page).toHaveTitle("kipitchat");
  } else {
    // The rail stays, and leads home.
    await expect(back).toBeHidden();
    await expect(mainNav(page).getByRole("link", { name: "Settings" })).toHaveAttribute("aria-current", "page");
    await mainNav(page).getByRole("link", { name: "Messages" }).click();
    await expect(home(page)).toBeFocused();
    await expect(page).toHaveTitle("kipitchat");
  }
});

// A page opens at its top, whatever the one before was scrolled to; back and forward find the place again.
test("pages open at the top, and back restores the place", async ({ admin: page, phone }) => {
  await page.setViewportSize({ width: phone ? 390 : 1280, height: 240 }); // too short for any of them
  const top = () => page.getByRole("heading", { level: 1 }).first().evaluate((h) => h.closest(".overflow-y-auto")!.scrollTop);
  // Told a frame later, as when a person scrolls: the page hears of it before the link is followed.
  const scrollTo = (y: number) =>
    page.getByRole("heading", { level: 1 }).first().evaluate(async (h, y) => {
      h.closest(".overflow-y-auto")!.scrollTop = y;
      await new Promise((r) => requestAnimationFrame(() => requestAnimationFrame(r)));
    }, y);
  const title = (name: string) => expect(page.getByRole("heading", { name, level: 1 })).toBeFocused();

  await page.goto("/admin");
  await expect(page.getByRole("searchbox")).toBeVisible();
  await expect.poll(async () => (await scrollTo(20), await top())).toBe(20); // once the list is in; the phone's picker still in view
  await openTab(page, "Audit log", "Admin");
  await expect(page.getByRole("heading", { name: "Audit log", level: 1 })).toBeVisible();
  expect(await top()).toBe(0);
  await page.goBack();
  await expect(page.getByRole("heading", { name: "People", level: 1 })).toBeVisible();
  await expect.poll(top).toBe(20);

  // Leaving a page for one of another kind.
  await page.goto("/settings");
  await expect.poll(async () => (await scrollTo(400), await top())).toBe(400);
  await page.locator('a[href="/"]').first().evaluate((a) => (a as HTMLElement).click());
  await expect(home(page)).toBeFocused();
  await page.goBack();
  await title("Account");
  await expect.poll(top).toBe(400);
});

// The audit log opens from the admin's menu; its filters are in the address.
for (const [lng, people, log, nothing] of [
  ["en", "People", "Audit log", "Nothing matches these filters"],
  ["fr", "Personnes", "Journal d'audit", "Rien ne correspond à ces filtres"],
] as const)
  test(`an admin reads the audit log (${lng})`, async ({ admin: page, baseURL }) => {
    await page.context().addCookies([{ name: "lang", value: lng, url: baseURL! }]);
    await page.goto("/admin");
    await expect(page.getByRole("heading", { name: people, level: 1 })).toBeVisible();
    await openTab(page, log, "Admin");
    await expect(page.getByRole("heading", { name: log, level: 1 })).toBeVisible();
    // The menu keeps the focus: its arrows go on to the next page.
    if (page.viewportSize()!.width >= 768) await expect(page.getByRole("tab", { name: log })).toBeFocused();
    await expect(page.getByRole("main").getByText(ADMIN).filter({ visible: true }).first()).toBeVisible();
    for (const width of (page.viewportSize()!.width < 1024 ? [390] : [1024, 1280, 1440])) {
      await page.setViewportSize({ width, height: 844 });
      expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth), `${width}px`).toBeLessThanOrEqual(0);
    }
    await page.goto("/admin/audit?email=nobody@e2e.test");
    await expect(page.getByText(nothing)).toBeVisible();
  });

// An email and a name with nowhere to break wrap or are cut: the account page doesn't scroll sideways.
test("a long email and name fit the account page", async ({ page }) => {
  const long = "maximilianealexandrinawolfeschlegelsteinhausen";
  const email = `${long}.${crypto.randomUUID().slice(0, 8)}@${long}.example`;
  await page.goto("/login");
  await signInAtProvider(page, email, { name: long });
  await expect(home(page)).toBeVisible();
  await page.goto("/settings");
  await expect(page.getByText(email)).toBeVisible();
  const right = await page.getByText(email).evaluate((e) => e.getBoundingClientRect().right - innerWidth);
  expect(right).toBeLessThanOrEqual(0);
  // The page scrolls on its own, sideways too when something is too wide.
  expect(await page.getByRole("main").locator("> div").first().evaluate((e) => e.scrollWidth - e.clientWidth)).toBe(0);
});

// Names as long as people make them: each ends in an ellipsis or goes on below, none is cut by its button or the screen.
test("long names fit", async ({ page, account: _, fromKipitid, phone }) => {
  const long = "Maximilienne-Alexandra de La Rochefoucauld-Montbel";
  const club = "Les amis du potager partagé de la rue des Lilas";
  const [max, word] = [await fromKipitid(long), await fromKipitid("Donaudampfschifffahrtsgesellschaftskapitän")];
  const made = async (path: string, data: object) => (await (await page.request.post(path, { data })).json()) as { id: string; code: string };
  const { id } = await made("/api/communities", { name: club });
  const { code } = await made(`/api/communities/${id}/invites`, {});
  for (const p of [max, word]) expect((await p.request.post(`/api/invites/${code}`)).ok(), "join").toBeTruthy();
  const channel = async (name: string, hidden: boolean) => (await made("/api/channels", { community_id: id, kind: "text", name, private: hidden })).id;
  const picnic = await channel("organisation-de-la-fête-des-voisins-et-du-vide-grenier", false);
  await channel("den", true);
  const { id: asked } = await (await max.request.post(`/api/channels/${picnic}/messages`, { data: { nonce: crypto.randomUUID(), body: "Who brings plums?" } })).json();
  const reply = { nonce: crypto.randomUUID(), body: "I do", reply_to: asked };
  expect((await page.request.post(`/api/channels/${picnic}/messages`, { data: reply })).ok(), "reply").toBeTruthy();
  if (phone) await page.setViewportSize({ width: 320, height: 640 });
  /** How far what is written runs out of its own box, and that box out of the screen. */
  const out = (what: Locator) =>
    what.evaluate((el) => {
      const box = el.getBoundingClientRect();
      const text = document.createRange();
      text.selectNodeContents(el);
      const ellipsis = [el, ...el.querySelectorAll("*")].some((e) => getComputedStyle(e).textOverflow === "ellipsis");
      const { left, right } = text.getBoundingClientRect();
      return Math.max(0, box.left - left, ellipsis ? 0 : right - box.right, box.right - innerWidth);
    });

  await page.goto(`/c/${id}/${picnic}`);
  const quote = page.getByRole("button", { name: `In reply to ${long}: Who brings plums?` });
  await expect(quote).toBeVisible();
  expect.soft(await out(quote.getByText("Who brings plums?", { exact: true })), "the quoted text").toBe(0);
  const composer = page.getByRole("textbox", { name: /^Message #organisation/ });
  const height = async () => (await composer.boundingBox())!.height;
  const empty = await height();
  await composer.fill("yes");
  expect.soft(empty, "an empty composer, as tall as a line").toBe(await height());

  await page.goto(`/c/${id}/nowhere`);
  const open = page.getByRole("link", { name: `Open ${club}` });
  await expect(open).toBeVisible();
  expect.soft(await out(open), "the way out of an unknown channel").toBe(0);
  await page.goto(`/i/${code}`);
  await expect(open).toBeVisible();
  expect.soft(await out(open), "the way in from an invite").toBe(0);

  await page.goto(`/c/${id}/settings?tab=channels`);
  await page.getByRole("button", { name: "Actions for den" }).click();
  await page.getByRole("menuitem", { name: "Who is in it" }).click();
  for (const name of [long, "Donaudampfschifffahrtsgesellschaftskapitän"]) {
    const label = page.getByRole("dialog", { name: "Who is in den" }).getByText(name, { exact: true });
    await expect(label).toBeVisible();
    expect.soft(await out(label), name).toBe(0);
  }

  if (phone) await max.setViewportSize({ width: 320, height: 640 });
  await max.goto("/settings");
  const kipitid = max.getByRole("link", { name: /^Open your localhost:\d+ account$/ }).first();
  await expect(kipitid).toBeVisible();
  expect.soft(await out(kipitid), "the way to the account at kipitid").toBe(0);
});

// Nothing pushes a page wider than the screen: no sideways scrolling.
test("pages fit the screen", async ({ page, account: _ }) => {
  for (const path of ["/", "/settings"]) {
    await page.goto(path);
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    const [scroll, inner] = await page.evaluate(() => [document.documentElement.scrollWidth, innerWidth]);
    expect(scroll, `${path} is ${scroll}px wide on a ${inner}px screen`).toBeLessThanOrEqual(inner);
  }
});

// The UI speaks the account's language: French, picked on the account page, follows it.
test("the app speaks French", async ({ page, account: _, phone }) => {
  await page.goto("/settings");
  await page.getByRole("group", { name: "Language" }).getByRole("radio", { name: "Français" }).click();
  await expect(page.getByRole("heading", { name: "Compte", level: 1 })).toBeVisible();
  await page.goto("/");
  await expect(page.getByText(/^Vous avez un lien d'invitation \?/).filter({ visible: true })).toBeVisible();
  await page.getByRole("link", { name: "Réglages" }).click();
  await expect(page.getByRole("heading", { name: "Compte", level: 1 })).toBeFocused();
  await expect(page).toHaveTitle("Réglages");
  const theme = page.getByRole("radiogroup", { name: "Thème" });
  await expect(theme.getByRole("radio")).toHaveText(["Clair", "Sombre", "Système"]);
  // Its words are longer than in English: the last one ends with its card's other settings, however narrow the phone.
  const right = async (of: typeof theme) => (({ x, width }) => x + width)((await of.boundingBox())!);
  for (const width of phone ? [360, 320] : [1024]) {
    await page.setViewportSize({ width, height: 780 });
    expect(await right(theme.getByRole("radio").last()), `at ${width}`).toBeLessThanOrEqual((await right(page.getByRole("group", { name: "Langue" }))) + 0.5);
  }
  // The kit's sheets are named in French too.
  await page.goto("/");
  await page.getByRole("button", { name: "Créer une communauté" }).first().click();
  await page.getByRole("dialog").getByRole("button", { name: "Fermer" }).click();
  await expect(page.getByRole("dialog")).toBeHidden();
});

// Light, dark or the device's, kept on this device. The theme is there before the app runs, so no page flashes the other
// one, and the browser's own bars take its colour.
test("the theme chosen on the account page is there from the first paint", async ({ page, account: _ }) => {
  type Look = { theme: string; scheme: string; bars?: string };
  await page.addInitScript(() => {
    const w = window as unknown as { look: () => Look; first?: Look };
    w.look = () => ({
      theme: document.documentElement.className,
      scheme: document.documentElement.style.colorScheme,
      bars: [...document.querySelectorAll<HTMLMetaElement>("meta[name=theme-color]")].find((m) => !m.media || matchMedia(m.media).matches)?.content,
    });
    // The page is read down to where the app goes: none of its modules has run.
    new MutationObserver((_, seen) => {
      if (!document.getElementById("root")) return;
      seen.disconnect();
      w.first = w.look();
    }).observe(document, { childList: true, subtree: true });
  });
  const look = () => page.evaluate(() => (window as unknown as { look: () => Look }).look());
  const first = () => page.evaluate(() => (window as unknown as { first: Look }).first);
  const dark = { theme: "dark", scheme: "dark", bars: "#0a0a0a" };
  const light = { theme: "light", scheme: "light", bars: "#ffffff" };
  const choose = (name: string) => page.getByRole("radiogroup", { name: "Theme" }).getByRole("radio", { name }).click();
  const background = () => page.evaluate(() => getComputedStyle(document.body).backgroundColor);

  await page.emulateMedia({ colorScheme: "light" });
  await page.goto("/settings");
  await expect(page.getByRole("radiogroup", { name: "Theme" }).getByRole("radio", { name: "System" })).toBeChecked();
  expect(await first()).toEqual(light);
  const white = await background();

  await choose("Dark");
  await expect.poll(look).toEqual(dark);
  expect(await background()).not.toBe(white);
  await page.reload();
  expect(await first(), "dark, on a light device").toEqual(dark);
  await expect(page.getByRole("radiogroup", { name: "Theme" }).getByRole("radio", { name: "Dark" })).toBeChecked();
  expect(await look()).toEqual(dark);

  await page.emulateMedia({ colorScheme: "dark" });
  await choose("Light");
  await expect.poll(look).toEqual(light);
  await page.reload();
  expect(await first(), "light, on a dark device").toEqual(light);

  // The device's again: as it is now, and as it changes.
  await choose("System");
  await expect.poll(look).toEqual(dark);
  await page.emulateMedia({ colorScheme: "light" });
  await expect.poll(look).toEqual(light);
});

test("the rail shows the version", async ({ page, account: _ }) => {
  await expect(home(page)).toBeVisible();
  await page.goto("/");
  await expect(mainNav(page).getByText(/^v\d+\.\d+\.\d+$/)).toBeVisible();
});

// Bo mentions Ana in one community; another has nothing new. The rail and the channel list tell
// them apart at a glance, and the open community from the others, in both themes and not by colour alone.
test("the rail and the channels show where you are and what is new", async ({ page, account: _, bo, phone }) => {
  const { id, general } = await orchard(page, bo);
  const made = async (path: string, data: object) => (await (await page.request.post(path, { data })).json()).id as string;
  const plums = await made("/api/channels", { community_id: id, kind: "text", name: "plums" });
  await made("/api/channels", { community_id: id, kind: "text", name: "pears" });
  await made("/api/communities", { name: "Quiet club" });
  await say(bo, general, "@Ana bring a basket");
  const list = mainNav(page).getByRole("list", { name: "Communities" });
  /** Of a community's row: whether anything is cut, the mark at the left of its link, and its tile's colour. */
  const row = (name: string) =>
    list.getByRole("listitem").filter({ has: page.getByRole("link", { name, exact: true }) }).evaluate((li) => {
      const box = (e: Element) => e.getBoundingClientRect();
      const clip = box(li.closest("ul")!);
      const link = box(li.querySelector("a")!);
      const drawn = [...li.querySelectorAll("*")].map(box).filter((b) => b.width && b.height);
      const marks = drawn.filter((b) => b.right <= link.left);
      const [tile, count] = [...li.querySelectorAll("a > span")].map(box);
      return {
        cut: drawn.some((b) => b.left < clip.left || b.right > clip.right || b.top < clip.top || b.bottom > clip.bottom),
        // The initials stand on the tile's middle, 14 px tall.
        over: count ? tile.top + tile.height / 2 + 5 > count.top : false,
        mark: marks.length ? { width: marks[0].width, height: marks[0].height } : null,
        tile: getComputedStyle(li.querySelector("a > span")!).backgroundColor,
      };
    });

  for (const colorScheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme });
    await page.goto("/");
    await expect(list.getByRole("link", { name: "Orchard, 1 mention", exact: true })).toBeVisible();
    const unread = await row("Orchard, 1 mention");
    expect(unread, "its count and its mark, whole, the count under its initials").toMatchObject({ cut: false, over: false, mark: { width: 4, height: 8 } });
    expect((await row("Quiet club")).mark).toBeNull();

    await list.getByRole("link", { name: "Quiet club", exact: true }).click();
    await expect(page.getByRole("heading", { name: "Quiet club", level: 1 })).toBeVisible();
    await expect.poll(async () => (await row("Quiet club")).mark?.height, "the open one's mark is longer").toBeGreaterThan(24);
    await expect.poll(async () => (await row("Quiet club")).tile).not.toBe((await row("Orchard, 1 mention")).tile);
  }

  await page.goto(`/c/${id}/${plums}`);
  if (phone) await page.getByRole("link", { name: "Back to channels" }).click();
  const colour = (name: string) =>
    page.getByRole("navigation", { name: "Channels", exact: true }).getByRole("link", { name, exact: true }).evaluate((a) => getComputedStyle(a).color);
  expect(await colour("general, 1 mention")).not.toBe(await colour("pears"));
});

// The row under the pointer isn't taken for the open one, and what the open one says stays readable, in both themes.
test("the open channel stands out from the one pointed at", async ({ page, account: _, bo, phone }) => {
  test.skip(phone, "no pointer, and the open channel hides the list");
  const { id, general } = await orchard(page, bo);
  await page.request.post("/api/channels", { data: { community_id: id, kind: "text", name: "plums" } });
  const channels = page.getByRole("navigation", { name: "Channels", exact: true });
  /** A row's background over what is under it, and the lowest contrast of its text and icons with it. */
  const row = (name: string) =>
    channels.getByRole("link", { name, exact: true }).evaluate((a) => {
      const canvas = document.createElement("canvas").getContext("2d", { willReadFrequently: true })!;
      const paint = (...colours: string[]) => {
        for (const c of colours) {
          canvas.fillStyle = c;
          canvas.fillRect(0, 0, 1, 1);
        }
        return [...canvas.getImageData(0, 0, 1, 1).data].slice(0, 3);
      };
      const light = (rgb: number[]) => rgb.map((v) => ((v /= 255) <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4)).reduce((sum, v, i) => sum + v * [0.2126, 0.7152, 0.0722][i], 0);
      const under = getComputedStyle(document.body).backgroundColor;
      const own = getComputedStyle(a).backgroundColor;
      const back = light(paint(under, own));
      const contrasts = [a, ...a.querySelectorAll("*")].map((e) => light(paint(under, own, getComputedStyle(e).color))).map((l) => (Math.max(l, back) + 0.05) / (Math.min(l, back) + 0.05));
      return { background: paint(under, own).join(), contrast: Math.min(...contrasts) };
    });
  for (const colorScheme of ["light", "dark"] as const) {
    await page.emulateMedia({ colorScheme });
    await page.goto(`/c/${id}/${general}`);
    await expect(page.getByRole("heading", { name: "general", level: 2 })).toBeVisible();
    await page.mouse.move(0, 0);
    const rest = await row("plums");
    await channels.getByRole("link", { name: "plums", exact: true }).hover();
    await expect.poll(async () => (await row("plums")).background, "pointed at").not.toBe(rest.background);
    const pointed = await row("plums");
    const open = await row("general");
    expect(open.background).not.toBe(rest.background);
    expect(open.background).not.toBe(pointed.background);
    expect(open.contrast, colorScheme).toBeGreaterThanOrEqual(4.5);
  }
});

// A button that is an icon alone says what it does, once: its name isn't its description too.
test("an icon button shows its name", async ({ page, account: _, bo, phone }) => {
  test.skip(phone, "no pointer");
  const { id, general } = await orchard(page, bo);
  await say(bo, general, "Plums");
  await page.goto(`/c/${id}/${general}`);
  for (const name of ["Messages", "Notifications for Orchard", "Notifications for #general", "Search messages", "Community settings"]) {
    const button = page.getByRole("button", { name, exact: true }).or(page.getByRole("link", { name, exact: true }));
    await button.hover();
    await expect(page.getByRole("tooltip")).toHaveText(name);
    await expect(button).toHaveAccessibleDescription("");
  }
  // A message's button has its whole text for a name, too long to show.
  await page.mouse.move(0, 0);
  const actions = page.getByRole("button", { name: /^Actions on Bo's message/ });
  await actions.focus();
  await page.keyboard.press("Shift+Tab");
  await page.keyboard.press("Tab"); // a tooltip opens at once for the keyboard
  await expect(actions).toBeFocused();
  await expect(page.getByRole("tooltip")).toHaveCount(0);
});
