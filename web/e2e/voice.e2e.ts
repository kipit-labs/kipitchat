import type { Page } from "@playwright/test";

import { expect, test } from "./fixtures";

/** A community of page's with a voice channel, lounge, and other in it; both on lounge. */
async function lounge(page: Page, other: Page) {
  const c = await (await page.request.post("/api/communities", { data: { name: "Band" } })).json();
  const ch = await (await page.request.post("/api/channels", { data: { community_id: c.id, kind: "voice", name: "lounge" } })).json();
  const { code } = await (await page.request.post(`/api/communities/${c.id}/invites`, { data: {} })).json();
  expect((await other.request.post(`/api/invites/${code}`)).ok(), "join").toBeTruthy();
  for (const p of [page, other]) {
    await p.goto(`/c/${c.id}/${ch.id}`);
    await expect(p.getByRole("heading", { name: "lounge", level: 2 })).toBeVisible();
  }
}

const people = (page: Page) => page.getByRole("list", { name: "In the channel" });
/** Someone in the voice channel; their accessible name says whether they talk, are muted or deafened. */
const person = (page: Page, name: string) => people(page).getByRole("listitem").filter({ hasText: name });
const said = (page: Page, name: string) => () => person(page, name).getAttribute("aria-label");

/** Counts the calls to getUserMedia: the microphone is asked for on Join only. */
async function countMicrophone(page: Page) {
  await page.addInitScript(() => {
    const w = window as unknown as { asked: number };
    w.asked = 0;
    const real = navigator.mediaDevices.getUserMedia.bind(navigator.mediaDevices);
    navigator.mediaDevices.getUserMedia = (c) => {
      w.asked++;
      return real(c);
    };
  });
}
const asked = (page: Page) => page.evaluate(() => (window as unknown as { asked: number }).asked);

test.describe("voice", () => {
  test.skip(({ browserName }) => browserName !== "chromium", "WebKit has no fake microphone; the phones check voice on Safari");

  // Ana and Bo join lounge and hear each other: each sees the other talk (the fake microphone beeps). Ana mutes and
  // deafens, Bo talks with push-to-talk (held, and V), then leaves; Ana, in another channel, leaves from the bar.
  test("people talk in a voice channel", async ({ page, account: _, bo }) => {
    await countMicrophone(page);
    await lounge(page, bo);
    await expect(page.getByText("No one is here")).toBeVisible();
    expect(await asked(page), "the microphone before Join").toBe(0);

    await page.getByRole("button", { name: "Join voice" }).click();
    await expect(person(page, "Ana")).toBeVisible();
    expect(await asked(page)).toBe(1);
    await expect(person(bo, "Ana")).toBeVisible();
    await expect(bo.getByRole("list", { name: "In lounge" }).getByRole("listitem", { name: /^Ana/ })).toBeVisible();
    await bo.getByRole("button", { name: "Join voice" }).click();
    await expect(page.getByRole("status").filter({ hasText: "Bo joined" })).toBeAttached();
    await expect(page.getByText("2 people in the channel")).toBeVisible();

    // The audio flows both ways: the server hears each of them.
    await expect.poll(said(bo, "Ana"), { timeout: 15_000 }).toContain("talking");
    await expect.poll(said(page, "Bo"), { timeout: 15_000 }).toContain("talking");
    await expect(bo.getByRole("status").filter({ hasText: "Ana is talking" })).toBeAttached();

    await page.getByRole("button", { name: "Mute" }).click();
    await expect(page.getByRole("button", { name: "Mute" })).toHaveAttribute("aria-pressed", "true");
    await expect.poll(said(bo, "Ana")).toBe("Ana, muted");
    await page.getByRole("button", { name: "Deafen" }).click();
    await expect.poll(said(bo, "Ana")).toBe("Ana, deafened");
    await page.getByRole("button", { name: "Deafen" }).click();
    await page.getByRole("button", { name: "Mute" }).click();
    await expect.poll(said(bo, "Ana"), { timeout: 15_000 }).toContain("talking");

    // Push-to-talk: silent until held, by the button or V.
    await bo.getByRole("button", { name: "Push to talk" }).click();
    await expect.poll(said(page, "Bo"), { timeout: 15_000 }).toBe("Bo");
    const hold = bo.getByRole("button", { name: "Hold to talk" });
    await hold.hover();
    await bo.mouse.down();
    await expect(hold).toHaveAttribute("aria-pressed", "true");
    await expect.poll(said(page, "Bo"), { timeout: 15_000 }).toContain("talking");
    await bo.mouse.up();
    await expect(hold).toHaveAttribute("aria-pressed", "false");
    await expect.poll(said(page, "Bo"), { timeout: 15_000 }).toBe("Bo");
    await bo.keyboard.down("v");
    await expect(hold).toHaveAttribute("aria-pressed", "true");
    await bo.keyboard.up("v");
    await expect(hold).toHaveAttribute("aria-pressed", "false");

    await bo.getByRole("button", { name: "Leave voice" }).click();
    await expect(bo.getByRole("button", { name: "Join voice" })).toBeVisible();
    await expect(person(page, "Bo")).toHaveCount(0);
    await expect(page.getByRole("status").filter({ hasText: "Bo left" })).toBeAttached();

    // Elsewhere, the call goes on in the bar under the channels.
    await page.getByRole("navigation", { name: "Channels" }).getByRole("link", { name: "general" }).click();
    await expect(page.getByRole("heading", { name: "general", level: 2 })).toBeVisible();
    const bar = page.getByRole("region", { name: "Voice call" });
    await expect(bar).toContainText("lounge");
    await expect(bar).toContainText("Connected");
    await bar.getByRole("button", { name: "Leave voice" }).click();
    await expect(bar).toBeHidden();
    await expect(bo.getByText("No one is here")).toBeVisible();
  });

  // The microphone refused or missing: the call says so, in words.
  test("a call without a microphone says why", async ({ page, account: _, bo }) => {
    await page.addInitScript(() => {
      navigator.mediaDevices.getUserMedia = () => Promise.reject(new DOMException("denied", (window as unknown as { gum: string }).gum));
      (window as unknown as { gum: string }).gum = "NotAllowedError";
    });
    await lounge(page, bo);
    await page.getByRole("button", { name: "Join voice" }).click();
    await expect(page.getByRole("alert")).toContainText("Microphone access was refused");
    await page.getByRole("button", { name: "Dismiss" }).click();
    await expect(page.getByRole("alert")).toBeHidden();

    await page.evaluate(() => ((window as unknown as { gum: string }).gum = "NotFoundError"));
    await page.getByRole("button", { name: "Join voice" }).click();
    await expect(page.getByRole("alert")).toContainText("No microphone found");
    await expect(bo.getByText("No one is here")).toBeVisible();
  });

  // At phone size the call's controls fit, push-to-talk a wide button to hold.
  test("a call at phone size", async ({ page, account: _, bo }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await lounge(page, bo);
    await page.getByRole("button", { name: "Join voice" }).click();
    await expect(person(page, "Ana")).toBeVisible();
    await page.getByRole("button", { name: "Push to talk" }).click();
    const hold = page.getByRole("button", { name: "Hold to talk" });
    await expect(hold).toBeInViewport();
    expect((await hold.boundingBox())?.width).toBeGreaterThan(300);
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
    await page.getByRole("link", { name: "Back to channels" }).click();
    await expect(page.getByRole("list", { name: "In lounge" }).getByRole("listitem", { name: /^Ana/ })).toBeVisible();
  });
});
