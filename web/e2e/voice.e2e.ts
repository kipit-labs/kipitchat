import type { Page } from "@playwright/test";

import { expect, openSettings, test } from "./fixtures";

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

const controls = (page: Page) => page.getByRole("group", { name: "Call controls" });
const bar = (page: Page) => page.getByRole("region", { name: "Voice call" });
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

    await controls(page).getByRole("button", { name: "Mute" }).click();
    await expect(controls(page).getByRole("button", { name: "Mute" })).toHaveAttribute("aria-pressed", "true");
    await expect.poll(said(bo, "Ana")).toBe("Ana, muted");
    await controls(page).getByRole("button", { name: "Deafen" }).click();
    await expect.poll(said(bo, "Ana")).toBe("Ana, deafened");
    await controls(page).getByRole("button", { name: "Deafen" }).click();
    await controls(page).getByRole("button", { name: "Mute" }).click();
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

    await controls(bo).getByRole("button", { name: "Leave voice" }).click();
    await expect(bo.getByRole("button", { name: "Join voice" })).toBeVisible();
    await expect(person(page, "Bo")).toHaveCount(0);
    await expect(page.getByRole("status").filter({ hasText: "Bo left" })).toBeAttached();

    // Elsewhere, the call goes on in the bar under the channels.
    await page.getByRole("navigation", { name: "Channels" }).getByRole("link", { name: "general" }).click();
    await expect(page.getByRole("heading", { name: "general", level: 2 })).toBeVisible();
    await expect(bar(page)).toContainText("lounge");
    await expect(bar(page)).toContainText("Connected");
    await bar(page).getByRole("button", { name: "Leave voice" }).click();
    await expect(bar(page)).toBeHidden();
    await expect(bo.getByText("No one is here")).toBeVisible();
  });

  // One click in the channel list joins, the open channel staying open; the next one opens the voice channel's page.
  // The call is docked on every page, its microphone panel too.
  test("joins from the channel list in one click", async ({ page, account: _, bo }) => {
    await lounge(page, bo);
    const channels = page.getByRole("navigation", { name: "Channels" });
    await channels.getByRole("link", { name: "general" }).click();
    await channels.getByRole("button", { name: "Join lounge" }).click();
    await expect(bar(page)).toContainText("Connected");
    await expect(page.getByRole("heading", { name: "general", level: 2 })).toBeVisible();
    const inLounge = page.getByRole("list", { name: "In lounge" }).getByRole("listitem", { name: /^Ana/ });
    await expect.poll(() => inLounge.getAttribute("aria-label"), { timeout: 15_000 }).toContain("talking");
    await channels.getByRole("button", { name: "Open lounge" }).click();
    await expect(page.getByRole("heading", { name: "lounge", level: 2 })).toBeVisible();
    await expect(person(page, "Ana")).toBeVisible();

    await openSettings(page);
    await bar(page).getByRole("button", { name: "Microphone" }).click();
    await expect(page.getByRole("dialog", { name: "Microphone" }).getByRole("button", { name: "Test" })).toBeVisible();
    await page.keyboard.press("Escape");
    await bar(page).getByRole("button", { name: "Leave voice" }).click();
    await expect(bar(page)).toBeHidden();
  });

  // On the call's page and in the bar elsewhere, no button is bigger or lower than the next.
  test("the call's buttons share one size", async ({ page, account: _, bo }) => {
    await lounge(page, bo);
    await page.getByRole("button", { name: "Join voice" }).click();
    await expect(person(page, "Ana")).toBeVisible();
    const icons = ["Mute", "Deafen", "Share your screen", "Microphone", "Leave voice"];
    const boxes = (where: ReturnType<typeof bar>, names: string[]) =>
      Promise.all(names.map(async (name) => (await where.getByRole("button", { name, exact: true }).boundingBox())!));
    const [first, ...rest] = await boxes(controls(page), icons);
    for (const b of rest) expect(b).toMatchObject({ y: first.y, width: first.width, height: first.height });
    expect(first.width).toBe(first.height);
    expect((await boxes(controls(page), ["Push to talk"]))[0]).toMatchObject({ y: first.y, height: first.height });

    await page.getByRole("navigation", { name: "Channels" }).getByRole("link", { name: "general" }).click();
    const [small, ...others] = await boxes(bar(page), icons);
    for (const b of others) expect(b).toMatchObject({ y: small.y, width: small.width, height: small.height });
    expect(small.width).toBe(small.height);
  });

  // Muted in one channel, Ana is muted in the next, and in the one joined after leaving, for her and for Bo.
  test("mute goes with you to the next voice channel", async ({ page, account: _, bo }) => {
    await lounge(page, bo);
    const community = new URL(page.url()).pathname.split("/")[2];
    const made = await page.request.post("/api/channels", { data: { community_id: community, kind: "voice", name: "studio" } });
    expect(made.ok()).toBeTruthy();
    // Beside the call's own page, where the bar shows: the community alone would open on the lounge again.
    const { channels: all } = await (await page.request.get(`/api/communities/${community}`)).json();
    await page.goto(`/c/${community}/${all[0].id}`);
    await bo.reload();
    const channels = page.getByRole("navigation", { name: "Channels" });
    await channels.getByRole("button", { name: "Join lounge" }).click();
    await expect(bar(page)).toContainText("Connected");
    const muted = bar(page).getByRole("button", { name: "Mute" });
    await muted.click();
    const seen = (name: string) => bo.getByRole("list", { name: `In ${name}` }).getByRole("listitem", { name: "Ana, muted", exact: true });
    await expect(seen("lounge")).toBeVisible();
    await channels.getByRole("button", { name: "Join studio" }).click();
    await expect(bar(page)).toContainText("Connected");
    await expect(muted).toHaveAttribute("aria-pressed", "true");
    await expect(seen("studio")).toBeVisible();
    await bar(page).getByRole("button", { name: "Leave voice" }).click();
    await channels.getByRole("button", { name: "Join lounge" }).click();
    await expect(muted).toHaveAttribute("aria-pressed", "true");
    await expect(seen("lounge")).toBeVisible();
  });

  // The microphone is tested from the account page: the meter hears it, a microphone can be picked, Stop lets it go.
  test("tests the microphone", async ({ page, account: _ }) => {
    await openSettings(page);
    await expect(page.getByText("Test it to see how loud you are.")).toBeVisible();
    await page.getByRole("button", { name: "Test", exact: true }).click();
    await expect(page.getByRole("status").filter({ hasText: "We hear you." })).toBeVisible();
    // The fake microphone beeps once a second: the bar is drawn as loud as the meter says.
    const bar = () => page.getByRole("meter", { name: "Level" }).evaluate((m) => (m.firstElementChild?.getBoundingClientRect().width ?? 0) / m.clientWidth);
    await expect.poll(bar, { intervals: [20] }).toBeGreaterThan(0.2);
    await page.getByRole("checkbox", { name: "Hear yourself during the test" }).click();
    await page.getByRole("combobox", { name: "Microphone" }).click();
    await page.getByRole("option", { name: /Fake/ }).last().click();
    await expect(page.getByRole("combobox", { name: "Microphone" })).toContainText("Fake");
    await expect(page.getByRole("status").filter({ hasText: "We hear you." })).toBeVisible();
    await page.getByRole("button", { name: "Stop the test" }).click();
    await expect(page.getByText("Test it to see how loud you are.")).toBeVisible();
    await page.reload();
    // Still the one picked once the browser listed them all, under the new ids it gives at each load in a private window.
    await page.getByRole("combobox", { name: "Microphone" }).click();
    await expect(page.getByRole("option", { name: /Fake/ })).toHaveCount(2);
    await expect(page.getByRole("option", { name: /Fake/ }).last()).toHaveAttribute("aria-selected", "true");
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
  // Ana shares her screen: Bo, on a phone, in French, is told and chooses to watch it; it plays, and ends for him when he
  // stops, then when she does. Someone who hasn't chosen to watch asks for nothing.
  test("a screen shared in a call", async ({ page, account: _, bo }) => {
    await bo.setViewportSize({ width: 390, height: 844 });
    await bo.addInitScript(() => Reflect.deleteProperty(MediaDevices.prototype, "getDisplayMedia")); // as on a phone
    const frames: string[] = [];
    bo.on("websocket", (ws) => ws.on("framereceived", (f) => frames.push(String(f.payload))));
    expect((await bo.request.patch("/api/me", { data: { language: "fr" } })).ok(), "French").toBeTruthy();
    await lounge(page, bo);
    const share = controls(page).getByRole("button", { name: "Share your screen" });
    await page.getByRole("button", { name: "Join voice" }).click();
    await expect(share).toBeEnabled();
    await bo.getByRole("button", { name: "Rejoindre le vocal" }).click();
    const boControls = bo.getByRole("group", { name: "Commandes de l'appel" });
    await expect(boControls.getByRole("button", { name: "Quitter le vocal" })).toBeVisible();
    await expect(boControls.getByRole("button", { name: "Partager votre écran" })).toHaveCount(0);

    await share.click();
    await expect(share).toHaveAttribute("aria-pressed", "true");
    await expect(page.getByText("You're sharing your screen.")).toBeVisible();
    await expect(bo.getByRole("status").filter({ hasText: "Ana partage son écran" })).toBeAttached();
    const watch = bo.getByRole("button", { name: "Regarder l'écran de Ana" });
    await expect(watch).toBeEnabled();
    expect(frames.filter((f) => f.includes("screen.offer")), "offered before asking").toHaveLength(0);

    await watch.click();
    const screen = bo.getByRole("figure", { name: "Écran de Ana" });
    await expect.poll(() => screen.locator("video").evaluate((v: HTMLVideoElement) => v.videoWidth), { timeout: 15_000 }).toBeGreaterThan(300);
    await expect(screen.getByText("En attente de l'image…")).toBeHidden();
    expect(await bo.evaluate(() => document.documentElement.scrollWidth <= innerWidth), "no sideways scroll").toBe(true);
    await screen.getByRole("button", { name: "Plein écran" }).click();
    await expect.poll(() => bo.evaluate(() => document.fullscreenElement?.tagName)).toBe("VIDEO");
    await bo.evaluate(() => document.exitFullscreen());
    await screen.getByRole("button", { name: "Ne plus regarder" }).click();
    await expect(screen).toHaveCount(0);

    await watch.click();
    await expect.poll(() => screen.locator("video").evaluate((v: HTMLVideoElement) => v.videoWidth), { timeout: 15_000 }).toBeGreaterThan(300);
    // A drop that comes back by itself leaves the screen shared, and watched.
    await page.evaluate(() => dispatchEvent(new Event("offline")));
    await expect(share).toBeDisabled();
    await page.evaluate(() => dispatchEvent(new Event("online")));
    await expect(share).toBeEnabled();
    await expect(share).toHaveAttribute("aria-pressed", "true");
    await expect(screen).toBeVisible();
    await page.getByRole("button", { name: "Stop sharing" }).click();
    await expect(screen).toHaveCount(0);
    await expect(watch).toHaveCount(0);
    await expect(share).toHaveAttribute("aria-pressed", "false");

    // Leaving the call ends her screen too.
    await share.click();
    await expect(watch).toBeEnabled();
    await controls(page).getByRole("button", { name: "Leave voice" }).click();
    await expect(watch).toHaveCount(0);
    await page.getByRole("button", { name: "Join voice" }).click();
    await expect(share).toHaveAttribute("aria-pressed", "false");
  });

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
    await expect(bar(page), "the page has the controls").toHaveCount(0);
    await page.getByRole("link", { name: "Back to channels" }).click();
    await expect(page.getByRole("list", { name: "In lounge" }).getByRole("listitem", { name: /^Ana/ })).toBeVisible();

    // In a text channel, over the messages: muting, the way back and leaving, or why the call ended.
    const channels = page.getByRole("navigation", { name: "Channels" });
    await expect(bar(page)).toHaveCount(1);
    await channels.getByRole("link", { name: "general" }).click();
    await expect(page.getByRole("heading", { name: "general", level: 2 })).toBeVisible();
    await expect(bar(page)).toHaveCount(1);
    await expect(bar(page)).toContainText("Connected");
    await bar(page).getByRole("button", { name: "Mute" }).click();
    await expect(bar(page).getByRole("button", { name: "Mute" })).toHaveAttribute("aria-pressed", "true");
    await expect(page.getByRole("textbox", { name: "Message #general" })).toBeInViewport();
    expect(await page.evaluate(() => document.documentElement.scrollWidth)).toBeLessThanOrEqual(390);
    await bar(page).getByRole("link", { name: /^lounge/ }).click();
    await expect(person(page, "Ana")).toBeVisible();
    await expect(bar(page)).toHaveCount(0);
    await page.goBack();
    await bar(page).getByRole("button", { name: "Leave voice" }).click();
    await expect(bar(page)).toHaveCount(0);
  });

  test("a call refused for too many tries says how long to wait", async ({ page, account: _, bo }) => {
    await page.routeWebSocket(/\/api\/ws$/, (ws) => {
      const server = ws.connectToServer();
      ws.onMessage((m) => {
        if (JSON.parse(String(m)).t === "voice.join") ws.send(JSON.stringify({ t: "voice.end", d: { code: "rate_limited", params: { retry_after: 7 } } }));
        else server.send(m);
      });
    });
    await lounge(page, bo);
    await page.getByRole("button", { name: "Join voice" }).click();
    await expect(page.getByRole("alert")).toContainText("Too many tries. Wait 7 seconds and try again.");
  });

  // The network or the socket down shows at once, not once the call has given up on it, and goes when it is back.
  test("a call whose connection drops says so until it is back", async ({ page, context, account: _, bo }) => {
    let drop = () => Promise.resolve();
    await page.routeWebSocket(/\/api\/ws$/, (ws) => {
      const server = ws.connectToServer();
      drop = async () => {
        await server.close();
        await ws.close({ code: 4000 });
      };
    });
    await lounge(page, bo);
    await page.getByRole("button", { name: "Join voice" }).click();
    await expect(person(page, "Ana")).toBeVisible();
    await page.getByRole("navigation", { name: "Channels" }).getByRole("link", { name: "general" }).click();
    await expect(bar(page)).toContainText("Connected");
    await context.setOffline(true);
    await expect(bar(page)).toContainText("Reconnecting", { timeout: 2000 });
    await context.setOffline(false);
    await expect(bar(page)).toContainText("Connected");
    const seen = page.evaluate(
      () =>
        new Promise<void>((resolve) => {
          const o = new MutationObserver(() => document.body.innerText.includes("Reconnecting") && resolve());
          o.observe(document.body, { subtree: true, childList: true, characterData: true });
        }),
    );
    await drop();
    await seen;
    await expect(bar(page)).toContainText("Connected");
    await expect(bo.getByRole("list", { name: "In the channel" }).getByRole("listitem", { name: /^Ana/ })).toBeVisible();
  });

  // A call that ends while a text channel is open on a phone says why there.
  test("a call that ends says why over a text channel on a phone", async ({ page, account: _, bo }) => {
    await page.setViewportSize({ width: 390, height: 844 });
    await lounge(page, bo);
    await page.getByRole("button", { name: "Join voice" }).click();
    await page.getByRole("link", { name: "Back to channels" }).click();
    await page.getByRole("navigation", { name: "Channels" }).getByRole("link", { name: "general" }).click();
    await expect(bar(page)).toContainText("Connected");
    const tab = await page.context().newPage();
    const lounges = await (await page.request.get(`/api/communities/${new URL(page.url()).pathname.split("/")[2]}`)).json();
    await tab.goto(`/c/${lounges.id}/${lounges.channels.find((c: { kind: string }) => c.kind === "voice").id}`);
    await tab.getByRole("button", { name: "Join voice" }).click();
    await expect(page.getByRole("alert")).toContainText("You joined voice in another tab");
    await page.getByRole("button", { name: "Dismiss" }).click();
    await expect(page.getByRole("alert")).toHaveCount(0);
  });
});
