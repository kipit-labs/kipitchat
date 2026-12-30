import type { Locator, Page } from "@playwright/test";

import { expect, test } from "./fixtures";
import { bar, controls, lounge, people, toGeneral } from "./voice";

const everyone = (page: Page) => people(page).getByRole("listitem");

/** A microphone the browser asks for, and nobody answers; WebKit gets one too. */
const neverAnswered = (page: Page) =>
  page.addInitScript(() => {
    const mediaDevices = Object.assign(new EventTarget(), { getUserMedia: () => new Promise(() => {}), enumerateDevices: async () => [] });
    Object.defineProperty(navigator, "mediaDevices", { value: mediaDevices });
  });

const noSidewaysScroll = async (page: Page) => expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), "no sideways scroll").toBe(true);

// Until the browser is answered the call says what it waits for. Its controls are there already: deafened, Ana shows as
// muted too, and unmuted she hears again. On a phone each takes a finger, 44 px, whole beside the longest name at 320 px.
test("a call waits for the microphone, its controls in reach", async ({ page, account: _, bo, phone }) => {
  await neverAnswered(page);
  await lounge(page, bo);
  const channels = page.getByRole("navigation", { name: "Channels" });
  const name = "The lounge where everyone of the band meets at noon";
  const [, , community, channel] = new URL(page.url()).pathname.split("/");
  expect((await page.request.patch(`/api/channels/${channel}`, { data: { name: name.slice(0, 50) } })).ok(), "rename").toBeTruthy();
  await page.goto(`/c/${community}`);
  if (!phone) await toGeneral(page);
  const icon = (button: string) => channels.getByRole("button", { name: button }).evaluate((b) => getComputedStyle(b.querySelector("svg")!).color);
  const before = await icon("Join The lounge");
  await channels.getByRole("button", { name: "Join The lounge" }).click();
  await expect(bar(page)).toContainText("Waiting for microphone access…");
  expect(await icon("Open The lounge"), "the channel you are in stands out").not.toBe(before);

  if (phone) {
    await page.setViewportSize({ width: 320, height: 700 });
    await toGeneral(page);
  }
  const mute = bar(page).getByRole("button", { name: "Mute" });
  const deafen = bar(page).getByRole("button", { name: "Deafen" });
  await deafen.click();
  for (const b of [mute, deafen]) await expect(b).toHaveAttribute("aria-pressed", "true");
  await mute.click();
  for (const b of [mute, deafen]) await expect(b).toHaveAttribute("aria-pressed", "false");

  for (const button of await bar(page).getByRole("button").all()) {
    await expect(button).toBeInViewport({ ratio: 1 });
    if (!phone) continue;
    const missed = await button.evaluate((b) => {
      const { x, y, width, height } = b.getBoundingClientRect();
      const [cx, cy] = [x + width / 2, y + height / 2];
      return [[-21, 0], [21, 0], [0, -21], [0, 21]].filter(([dx, dy]) => !b.contains(document.elementFromPoint(cx + dx, cy + dy)));
    });
    expect(missed, `where ${await button.getAttribute("aria-label")} is out of a finger's reach`).toEqual([]);
  }
  await noSidewaysScroll(page);
});

test.describe("the voice page", () => {
  // No service worker: it would answer the requests page.route changes.
  test.use({ serviceWorkers: "block" });

  // Someone alone sits large in the middle of the page; a crowd is smaller and fits the narrowest phone.
  test("the people of a voice channel are centred, larger when few", async ({ page, account: _, bo }) => {
    let people: unknown[] = [];
    await page.route(/\/api\/communities\/\w+\/voice$/, (route) => route.fulfill({ json: people }));
    await lounge(page, bo);
    const [, , community_id, channel_id] = new URL(page.url()).pathname.split("/");
    const crowd = (n: number) =>
      Array.from({ length: n }, (_, i) => ({ community_id, channel_id, user_id: `u${i}`, name: `Person ${i} of a rather long name`, muted: true, deafened: false, talking: false, ringing: false, sharing: false }));
    /** How wide the avatars are, after checking that the row they share is in the middle of the page. */
    const width = async (n: number) => {
      people = crowd(n);
      await page.reload();
      await expect(everyone(page)).toHaveCount(n);
      const boxes = await Promise.all((await everyone(page).all()).map(async (p) => (await p.boundingBox())!));
      const row = boxes.filter((b) => b.y === boxes[0].y);
      if (n > 1) expect(row.length, "side by side, however long their names").toBeGreaterThan(1);
    const frame = (await controls(page).boundingBox())!;
      const [left, right] = [row[0].x - frame.x, frame.x + frame.width - (row.at(-1)!.x + row.at(-1)!.width)];
      expect(Math.abs(left - right), "as much room on each side").toBeLessThan(2);
      await noSidewaysScroll(page);
      return (await everyone(page).first().getByRole("img").boundingBox())!.width;
    };
    const alone = await width(1);
    expect(alone).toBeGreaterThanOrEqual(96);
    const { y, height } = (await everyone(page).first().boundingBox())!;
    const foot = (await controls(page).boundingBox())!.y;
    expect(Math.abs(y + height / 2 - foot / 2), "halfway down").toBeLessThan(80);
    await page.setViewportSize({ width: 320, height: 700 });
    await width(2);
    expect(await width(12)).toBeLessThan(alone);
  });
});

test.describe("in a call", () => {
  test.skip(({ browserName }) => browserName !== "chromium", "WebKit has no fake microphone; the phones check voice on Safari");

  // The foot of the page keeps its height as the call goes from Join to connected, push-to-talk on or off.
  test("joining doesn't move the page's foot", async ({ page, account: _, bo }) => {
    await lounge(page, bo);
    const foot = async () => (await controls(page).boundingBox())!;
    for (const width of [320, 390, 768, 1440]) {
      await page.setViewportSize({ width, height: 800 });
      for (const ptt of [true, false]) {
        const before = await foot();
        await page.getByRole("button", { name: "Join voice" }).click();
        await expect(controls(page)).toContainText("Connected");
        expect(await foot(), `at ${width} px`).toEqual(before);
        await page.getByRole("button", { name: "Push to talk" }).click();
        await expect(page.getByRole("button", { name: "Hold to talk" })).toBeVisible({ visible: ptt });
        await controls(page).getByRole("button", { name: "Leave voice" }).click();
        await expect(page.getByRole("button", { name: "Join voice" })).toBeVisible();
      }
    }
  });

  // Away from the call's page, the bar says push-to-talk is on, and when it lets Ana be heard. Pointed at, a control
  // says its name; under the channel, Ana's icons line up with the channel's own.
  test("the bar shows push-to-talk", async ({ page, account: _, bo }) => {
    await lounge(page, bo);
    await page.getByRole("button", { name: "Join voice" }).click();
    await expect(controls(page)).toContainText("Connected");
    await page.getByRole("button", { name: "Push to talk" }).click();
    await toGeneral(page);
    await expect(bar(page)).toContainText("Push to talk");
    await page.keyboard.down("v");
    await expect(bar(page)).toContainText("You're talking");
    await page.keyboard.up("v");
    await expect(bar(page)).toContainText("Push to talk");
    await bar(page).getByRole("button", { name: "Mute" }).click();
    await page.keyboard.down("v");
    await expect(bar(page), "muted, held or not").toContainText("Push to talk");
    await page.keyboard.up("v");

    for (const name of ["Deafen", "Share your screen", "Microphone", "Leave voice", "Mute"]) {
      await bar(page).getByRole("button", { name, exact: true }).hover();
      await expect(page.getByRole("tooltip", { name })).toBeVisible();
    }
    const right = async (what: Locator) => what.boundingBox().then((b) => b!.x + b!.width);
    const row = await right(page.getByRole("button", { name: "Open lounge" }));
    expect(await right(page.getByRole("list", { name: "In lounge" }).getByRole("listitem").locator("svg").last())).toBe(row - 8);
  });
});
