import type { Locator, Page } from "@playwright/test";

import { expect, hold, openActions, orchard, say, test } from "./fixtures";

const list = (page: Page) => page.getByRole("list", { name: "Messages in #general" });
const message = (page: Page, text: string) => list(page).getByRole("listitem").filter({ has: page.getByText(text, { exact: true }) }).first();
const bar = (m: Locator) => m.getByRole("toolbar", { name: "Message actions" });
const more = (m: Locator) => m.getByRole("button", { name: /^Actions on / });
const composer = (page: Page) => page.getByRole("textbox", { name: "Message #general" });
const box = async (l: Locator) => (await l.boundingBox())!;

const long = "The plums by the wall are ripe and the wasps know it already, so bring a ladder and gloves. ".repeat(3).trim();

/** page's community with Bo, open on its #general, where Ana wrote two messages in a row, then a long one, and Bo answered the first. */
async function talk(page: Page, bo: Page) {
  const { id, general } = await orchard(page, bo);
  await say(page, general, "Plums are ripe");
  await say(page, general, "ok");
  await say(page, general, long);
  const [first] = await (await bo.request.get(`/api/channels/${general}/messages`)).json();
  const reply = await bo.request.post(`/api/channels/${general}/messages`, { data: { nonce: crypto.randomUUID(), body: "Which ones?", reply_to: first.id } });
  expect(reply.ok(), "reply").toBeTruthy();
  await page.goto(`/c/${id}/${general}`);
  await expect(message(page, "Which ones?")).toBeVisible();
  return { id, general };
}

test.describe("with a mouse", () => {
  test.skip(({ isMobile }) => isMobile, "a phone has no pointer to rest on a message");

  // The first of a group, the ones under it, one line or several, and an answer under its quote.
  test("the bar stays on its message's row", async ({ page, account: _, bo }) => {
    await talk(page, bo);
    for (const [text, above] of [
      ["Plums are ripe", page.getByText(new Date().toLocaleDateString("en-US", { dateStyle: "full" }))],
      ["ok", undefined],
      [long, undefined],
      ["Which ones?", page.getByRole("button", { name: "In reply to Ana: Plums are ripe" })],
    ] as const) {
      const m = message(page, text);
      await expect(bar(m)).toHaveCSS("opacity", "0");
      await m.hover();
      await expect(bar(m)).toHaveCSS("opacity", "1");
      const [row, it] = [await box(m), await box(bar(m))];
      expect(it.y, `${text} top`).toBeGreaterThanOrEqual(row.y);
      expect(it.y + it.height, `${text} bottom`).toBeLessThanOrEqual(row.y + row.height);
      expect(it.x + it.width, `${text} right`).toBeLessThanOrEqual(row.x + row.width);
      // On its first line: not on the date or the quote over it (2 px apart at most, the row's own padding).
      if (above) expect(it.y, `${text} under what is above`).toBeGreaterThanOrEqual((await box(above)).y + (await box(above)).height - 2);
      else expect(it.y - row.y, `${text} first line`).toBeLessThan(2);
    }
  });

  test("the bar covers no text, and stays in view on a message cut at the top", async ({ page, account: _, bo }) => {
    await talk(page, bo);
    const m = message(page, long);
    await m.hover();
    const it = await box(bar(m));
    const covered = await m.getByText(long).evaluate((el, it) => {
      const text = document.createRange();
      text.selectNodeContents(el);
      return [...text.getClientRects()].filter((r) => r.width && r.right > it.x + 1 && r.bottom > it.y + 1 && r.top < it.y + it.height - 4).length;
    }, it);
    expect(covered, "lines under the bar").toBe(0);

    await page.setViewportSize({ width: 1024, height: 300 });
    const top = (await box(list(page))).y;
    await m.evaluate((el) => {
      el.closest("ol")!.scrollTop += el.getBoundingClientRect().top - el.closest("ol")!.getBoundingClientRect().top + 30;
    });
    expect((await box(m)).y).toBeLessThan(top);
    await page.mouse.move((await box(m)).x + 60, top + 10);
    await expect(bar(m)).toHaveCSS("opacity", "1");
    expect((await box(bar(m))).y).toBeGreaterThanOrEqual(top);
    await bar(m).getByRole("button", { name: "Reply" }).click();
    await expect(page.getByText("Replying to Ana")).toBeVisible();
  });

  test("a message takes a reaction, a reply and an edit straight from its bar", async ({ page, account: _, bo }) => {
    await talk(page, bo);
    const his = message(page, "Which ones?");
    await his.hover();
    await expect(bar(his).getByRole("button", { name: "Edit" })).toHaveCount(0); // not hers
    await bar(his).getByRole("button", { name: "React with 👍" }).click();
    await expect(his.getByRole("group", { name: "Reactions" }).getByRole("button")).toHaveAccessibleName("👍 from you");
    await expect(bar(his).getByRole("button", { name: "Take back your 👍" })).toHaveAttribute("aria-pressed", "true");
    await bar(his).getByRole("button", { name: "Take back your 👍" }).click();
    await expect(his.getByRole("group", { name: "Reactions" })).toHaveCount(0);

    // Used, it goes with the mouse all the same.
    const hers = message(page, "ok");
    await hers.hover();
    await expect(bar(hers)).toHaveCSS("opacity", "1");
    await expect(bar(his)).toHaveCSS("opacity", "0");
    await his.hover();
    await bar(his).getByRole("button", { name: "Reply" }).click();
    await expect(page.getByText("Replying to Bo")).toBeVisible();
    await expect(composer(page)).toBeFocused();

    await hers.hover();
    await bar(hers).getByRole("button", { name: "Edit" }).click();
    await expect(composer(page)).toBeFocused();
    await expect(composer(page)).toHaveValue("ok");
    await page.keyboard.type("ay");
    await page.keyboard.press("Enter");
    await expect(list(page).getByText(/^okay/)).toBeVisible(); // "(edited)" comes after
  });

  // Six tooltips a message slow a long channel down, and the menu's would hold the whole message.
  test("the bar's buttons open no tooltip", async ({ page, account: _, bo }) => {
    await talk(page, bo);
    const m = message(page, "ok");
    await more(message(page, long)).focus();
    await page.keyboard.press("Shift+Tab");
    await expect(more(m)).toBeFocused();
    await expect(page.getByRole("tooltip")).toHaveCount(0);
    await page.keyboard.press("ArrowLeft");
    await expect(bar(m).getByRole("button", { name: "Edit" })).toBeFocused();
    await expect(page.getByRole("tooltip")).toHaveCount(0);
  });

  // One stop per message for Tab, the menu; the arrows go along the bar from there.
  test("the bar takes only the keyboard", async ({ page, account: _, bo }) => {
    await talk(page, bo);
    const m = message(page, "ok");
    await more(message(page, long)).focus();
    await page.keyboard.press("Shift+Tab");
    await expect(more(m)).toBeFocused();
    await expect(bar(m)).toHaveCSS("opacity", "1");
    await page.keyboard.press("ArrowLeft");
    await expect(bar(m).getByRole("button", { name: "Edit" })).toBeFocused();
    await page.keyboard.press("ArrowLeft");
    await expect(bar(m).getByRole("button", { name: "Reply" })).toBeFocused();
    await page.keyboard.press("ArrowLeft");
    await page.keyboard.press("Enter");
    await expect(m.getByRole("group", { name: "Reactions" }).getByRole("button")).toHaveAccessibleName("😂 from you");
    await page.keyboard.press("ArrowRight");
    await page.keyboard.press("Enter");
    await expect(page.getByText("Replying to Ana")).toBeVisible();
    await expect(composer(page)).toBeFocused();
  });
});

test.describe("with a finger", () => {
  test.skip(({ isMobile }) => !isMobile, "a desktop has the bar");

  test("holding a message opens its menu, and nothing else shows on it", async ({ page, account: _, bo }) => {
    await talk(page, bo);
    const m = message(page, "ok");
    // Left for screen readers, which can't hold: one button, not to be tapped by mistake.
    await expect(bar(m).getByRole("button")).toHaveCount(1);
    expect((await box(bar(m))).width).toBeLessThanOrEqual(1);
    await openActions(more(m));
    await expect(page.getByRole("menuitem", { name: "React with 🎉" })).toBeVisible();
    await page.getByRole("menuitem", { name: "Edit" }).click();
    await expect(composer(page)).toHaveValue("ok");
    await expect(composer(page)).toBeFocused();
    await page.getByRole("button", { name: "Stop editing" }).click();

    // Closed without a choice, the focus stays on the message.
    await openActions(more(m));
    await page.keyboard.press("Escape");
    await expect(page.getByRole("menu")).toHaveCount(0);
    await expect(m).toBeFocused();
    expect((await box(bar(m))).width).toBeLessThanOrEqual(1);
  });

  // With a keyboard on the phone the menu's button shows, at the right edge of the list.
  test("the menu's button, reached from a keyboard, leaves the list still sideways", async ({ page, account: _, bo }) => {
    await talk(page, bo);
    for (const width of [390, 320]) {
      await page.setViewportSize({ width, height: 780 });
      const button = more(message(page, "Which ones?"));
      await button.focus();
      await page.keyboard.press("ArrowLeft");
      await page.keyboard.press("ArrowRight");
      await expect(button).toBeFocused();
      expect((await box(button)).width, "shown").toBeGreaterThanOrEqual(24);
      expect(await list(page).evaluate((ol) => ol.scrollWidth - ol.clientWidth), `at ${width}`).toBe(0);
    }
  });

  test("a tap or a scroll opens no menu", async ({ page, account: _, bo }) => {
    await page.clock.install();
    await talk(page, bo);
    const m = message(page, "ok");
    const lift = await hold(m);
    await page.clock.runFor(300);
    await lift();
    await page.clock.runFor(2000);
    await expect(page.getByRole("menu")).toHaveCount(0);
    // The browser takes the finger for a scroll.
    await (await hold(m))("pointercancel");
    await page.clock.runFor(2000);
    await expect(page.getByRole("menu")).toHaveCount(0);
    await hold(m);
    await page.clock.runFor(600);
    await expect(page.getByRole("menu")).toBeVisible();
  });

  // What the finger is on takes no press as it lifts: the menu has it.
  test("holding a name opens the message's menu, tapping it the person's card", async ({ page, account: _, bo }) => {
    await talk(page, bo);
    const name = message(page, "Which ones?").getByRole("button", { name: "Bo", exact: true });
    const pressed = await name.elementHandle();
    const lift = await hold(name);
    await expect(page.getByRole("menu")).toBeVisible();
    await lift();
    await pressed!.evaluate((el) => el.dispatchEvent(new MouseEvent("click", { detail: 1, bubbles: true, cancelable: true })));
    await page.keyboard.press("Escape");
    await expect(page.getByRole("menu")).toHaveCount(0);
    await expect(page.getByRole("dialog")).toHaveCount(0);
    await name.tap();
    await expect(page.getByRole("dialog", { name: "Bo" })).toBeVisible();
  });

  test("holding a picture opened from a message leaves it to the phone", async ({ page, account: _, bo }) => {
    await page.clock.install();
    const { id, general } = await orchard(page, bo);
    await page.goto(`/c/${id}/${general}`);
    const chooser = page.waitForEvent("filechooser");
    await page.getByRole("button", { name: "Add a picture" }).click();
    await (await chooser).setFiles("public/icon-192.png");
    await page.getByRole("button", { name: "Send", exact: true }).click();
    await list(page).getByRole("button", { name: "Picture from Ana" }).click();
    const opened = page.getByRole("dialog").getByRole("img");
    await expect(opened).toBeVisible();
    await hold(opened);
    await page.clock.runFor(2000);
    await expect(page.getByRole("menu")).toHaveCount(0);
  });
});

// Holding a message selects none of its text on a phone: the menu copies it.
test("a message's text is copied from its menu", async ({ page, account: _, bo }) => {
  await page.addInitScript(() => {
    Object.defineProperty(navigator, "clipboard", { value: { writeText: async (text: string) => void Object.assign(window, { copied: text }) } });
  });
  const { general } = await talk(page, bo);
  await say(bo, general, "take **some**");
  const m = message(page, "take some");
  await openActions(more(m));
  await page.getByRole("menuitem", { name: "Copy text" }).click();
  await expect(page.getByText("Copied", { exact: true })).toBeVisible();
  expect(await page.evaluate(() => (window as unknown as { copied: string }).copied)).toBe("take **some**");
});
