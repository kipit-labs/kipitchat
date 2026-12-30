import type { Page } from "@playwright/test";

import { befriend, expect, mainNav, openActions, openSettings, orchard, say, test } from "./fixtures";

const incoming = (page: Page) => page.getByRole("region", { name: "Incoming call" });
const controls = (page: Page) => page.getByRole("group", { name: "Call controls" });
const person = (page: Page, name: string) => page.getByRole("list", { name: "In the call" }).getByRole("listitem").filter({ hasText: name });

/** Opens the conversation with a friend, from the home page. */
async function open(page: Page, name: string) {
  await page.getByRole("list", { name: "Messages", exact: true }).getByRole("link", { name }).click();
  await expect(page.getByRole("heading", { name, level: 2 })).toBeVisible();
}

/** Calls the friend of the conversation open on page, from a bare socket: WebKit has no fake microphone. Resolves to the
 * code the call ended with. */
const ring = (page: Page) =>
  page.evaluate(
    (channel_id) =>
      new Promise<string>((resolve) => {
        const ws = new WebSocket(`ws://${location.host}/api/ws`);
        ws.onopen = () => ws.send(JSON.stringify({ t: "voice.join", d: { channel_id } }));
        ws.onmessage = (e) => {
          const f = JSON.parse(e.data as string);
          if (f.t === "voice.end") resolve(f.d.code);
        };
      }),
    new URL(page.url()).pathname.split("/").pop(),
  );

/** As ring, for the caller to give up: resolves to how, once it rings. */
async function ringing(page: Page) {
  const channel = new URL(page.url()).pathname.split("/").pop();
  const ws = await page.evaluateHandle(
    (channel_id) =>
      new Promise<WebSocket>((resolve) => {
        const ws = new WebSocket(`ws://${location.host}/api/ws`);
        ws.onopen = () => ws.send(JSON.stringify({ t: "voice.join", d: { channel_id } }));
        ws.onmessage = (e) => (JSON.parse(e.data as string).t === "voice.offer" ? resolve(ws) : undefined);
      }),
    channel,
  );
  return { channel: channel!, giveUp: () => ws.evaluate((ws) => ws.close()) };
}

const log = (page: Page, name: string) => page.getByRole("list", { name: `Messages with ${name}` });

// The caller gives up before an answer.
test("a call missed shows in the conversation, unread, and can be replied to", async ({ fromKipitid }) => {
  const ana = await fromKipitid("Ana");
  const bo = await fromKipitid("Bo");
  await befriend(ana, bo);
  await open(ana, "Bo");
  const { giveUp } = await ringing(ana);
  await expect(incoming(bo)).toBeVisible();
  await giveUp();
  await expect(incoming(bo)).toBeHidden();
  await expect(mainNav(bo).getByRole("link", { name: "Messages, 1 unread message" })).toBeVisible();
  await expect(log(ana, "Bo").getByText("Missed call", { exact: true })).toBeVisible();

  await open(bo, "Ana");
  await expect(log(bo, "Ana").getByText("Missed call", { exact: true })).toBeVisible();
  // It is no text to edit nor copy. The reactions have no words.
  const actions = (page: Page) => page.getByRole("button", { name: /^Actions on Ana's message.*Missed call$/ });
  const choices = (page: Page) => page.getByRole("menuitem").filter({ hasText: /\w/ });
  await openActions(actions(bo));
  await expect(choices(bo)).toHaveText(["Reply"]);
  await bo.getByRole("menuitem", { name: "Reply" }).click();
  await bo.getByRole("textbox", { name: "Message Ana" }).fill("I was out");
  await bo.getByRole("button", { name: "Send", exact: true }).click();
  await expect(log(ana, "Bo").getByRole("button", { name: "In reply to Ana: Missed call" })).toBeVisible();
  await expect(log(ana, "Bo").getByRole("listitem").filter({ has: actions(ana) }).getByRole("button", { name: "Edit" })).toHaveCount(0);
  await openActions(actions(ana));
  await expect(choices(ana)).toHaveText(["Reply", "Delete"]);
});

// Bo can't talk and writes it; Ana is on another page when her call ends.
test("a call missed leaves what the other wrote meanwhile unread for the caller", async ({ fromKipitid }) => {
  const ana = await fromKipitid("Ana");
  const bo = await fromKipitid("Bo");
  await befriend(ana, bo);
  await open(ana, "Bo");
  const { channel, giveUp } = await ringing(ana);
  await say(ana, channel, "Free?");
  await expect(log(ana, "Bo").getByText("Free?")).toBeVisible();
  await ana.goBack();
  await expect(log(ana, "Bo")).toHaveCount(0);
  await say(bo, channel, "In a meeting");
  await giveUp();
  await expect(mainNav(bo).getByRole("link", { name: "Messages, 1 unread message" })).toBeVisible();
  await ana.getByRole("list", { name: "Messages", exact: true }).getByRole("link", { name: "Bo, 1 unread message" }).click();
  await expect(log(ana, "Bo").getByText("Missed call", { exact: true })).toBeVisible();
  await expect(log(ana, "Bo").getByRole("listitem")).toHaveText([/Free\?/, "New messages", /In a meeting/, /Missed call/]);
});

// The one called needs no microphone to decline.
test("a friend's call rings on any page, and can be declined", async ({ fromKipitid }) => {
  const ana = await fromKipitid("Ana");
  const bo = await fromKipitid("Bo");
  await befriend(ana, bo);
  await open(ana, "Bo");
  await bo.goto("/settings");
  await expect(bo.getByRole("heading", { name: "Account", level: 1 })).toBeVisible();
  const ended = ring(ana);
  await expect(incoming(bo).getByRole("alert")).toHaveText("Ana is calling you");
  await expect(incoming(bo).getByRole("button", { name: "Answer" })).toBeInViewport();
  await expect(bo).toHaveTitle("Ana is calling you · Settings · kipitchat");
  await incoming(bo).getByRole("button", { name: "Decline" }).click();
  await expect(incoming(bo)).toBeHidden();
  await expect(bo).toHaveTitle("Settings · kipitchat");
  expect(await ended).toBe("voice_declined");
});

// An open dialog, sheet or menu keeps the focus and the presses to itself, but not the call's: Answer and Decline work by
// tap or click and by keyboard over it, whichever came first, and it stays open.
test("a call can be declined over a dialog, a sheet and a menu", async ({ fromKipitid, phone }) => {
  const ana = await fromKipitid("Ana");
  const bo = await fromKipitid("Bo");
  await befriend(ana, bo);
  await open(ana, "Bo");
  const { id, general } = await orchard(ana, bo);
  await say(ana, general, "Plums");
  await bo.goto(`/c/${id}/${general}`);
  await expect(bo.getByRole("heading", { name: "general", level: 2 })).toBeVisible();
  const decline = incoming(bo).getByRole("button", { name: "Decline" });
  const press = () => (phone ? decline.tap() : decline.click());
  let ended: Promise<string>;
  /** The caller hears of it, maybe before Bo's page does: the next call waits for both. */
  const declined = async () => {
    expect(await ended).toBe("voice_declined");
    await expect(incoming(bo)).toBeHidden();
  };

  // A dialog open before the call; the keyboard's way in is after its last button, and the way out leads back.
  const search = bo.getByRole("button", { name: /^Search/ });
  await search.click();
  const dialog = bo.getByRole("dialog");
  await expect(dialog).toBeVisible();
  ended = ring(ana);
  await expect(decline).toBeInViewport();
  await press();
  await declined();
  await expect(dialog).toBeVisible();
  ended = ring(ana);
  await expect(decline).toBeVisible();
  await dialog.getByRole("button", { name: "Close" }).focus();
  await bo.keyboard.press("Tab");
  await expect(decline).toBeFocused();
  await bo.keyboard.press("Tab");
  await expect(incoming(bo).getByRole("button", { name: "Answer" })).toBeFocused();
  await bo.keyboard.press("Tab");
  await expect(dialog.locator(":focus")).toBeVisible();
  await bo.keyboard.press("Shift+Tab");
  await bo.keyboard.press("Shift+Tab");
  await expect(decline).toBeFocused();
  await bo.keyboard.press("Enter");
  await declined();
  await expect(dialog.locator(":focus"), "the focus is back in the dialog").toBeVisible();
  await bo.keyboard.press("Escape");
  await expect(dialog).toBeHidden();

  // A menu opened while it rings.
  ended = ring(ana);
  await expect(decline).toBeVisible();
  await openActions(bo.getByRole("button", { name: "Actions on Ana's message" }));
  await expect(bo.getByRole("menu")).toBeVisible();
  await bo.keyboard.press("Tab");
  await expect(decline).toBeFocused();
  await press();
  await declined();
  await expect(bo.getByRole("menu")).toBeVisible();
});

test.describe("calls", () => {
  test.skip(({ browserName }) => browserName !== "chromium", "WebKit has no fake microphone; the phones check voice on Safari");

  // Ana calls Bo, who answers from another page; they hear each other (the fake microphone beeps), from the conversation
  // to any page, until each hangs up.
  test("two friends call each other from their conversation", async ({ fromKipitid }) => {
    const ana = await fromKipitid("Ana");
    const bo = await fromKipitid("Bo");
    await befriend(ana, bo);
    await open(ana, "Bo");
    await bo.goto("/settings");
    await ana.getByRole("button", { name: "Call Bo" }).click();
    await expect(ana.getByText("Calling Bo…")).toBeVisible();
    // Who is called shows, not Ana alone in a call that isn't one yet; the bar says it too.
    await expect(ana.getByRole("region", { name: "Call with Bo" }).getByRole("img", { name: "Bo" })).toBeVisible();
    await expect(person(ana, "Ana")).toHaveCount(0);
    const bar = ana.getByRole("region", { name: "Voice call" });
    await mainNav(ana).getByRole("link", { name: "Settings" }).click();
    await expect(bar).toContainText("Calling…");
    await expect(bar).not.toContainText("Connected");
    await ana.goBack();
    await incoming(bo).getByRole("button", { name: "Answer" }).click();
    await expect(bo.getByRole("heading", { name: "Ana", level: 2 })).toBeVisible();
    await expect(incoming(bo)).toBeHidden();
    await expect(ana.getByText("Calling Bo…")).toBeHidden();
    await expect(ana.getByRole("status").filter({ hasText: "Bo joined" })).toBeAttached();
    for (const [page, other] of [[ana, "Bo"], [bo, "Ana"]] as const)
      await expect.poll(() => person(page, other).getAttribute("aria-label"), { timeout: 15_000 }).toContain("talking");

    // Elsewhere, the bar leads back to it.
    await mainNav(ana).getByRole("link", { name: "Settings" }).click();
    await expect(bar).toContainText("Connected");
    await bar.getByRole("link", { name: /^Bo/ }).click();
    await expect(person(ana, "Bo")).toBeVisible();

    // Bo hangs up: Ana stays, Bo isn't rung again and can come back.
    await controls(bo).getByRole("button", { name: "Leave voice" }).click();
    await expect(person(ana, "Bo")).toHaveCount(0);
    await expect(bo.getByRole("button", { name: "Join the call" })).toBeVisible();
    await expect(incoming(bo)).toBeHidden();
    await controls(ana).getByRole("button", { name: "Leave voice" }).click();
    await expect(bo.getByRole("button", { name: "Call Ana" })).toBeVisible();
  });

  // Answered over the microphone's panel, from the keyboard; muted before it, still muted in it.
  test("answers over a dialog, still muted", async ({ fromKipitid }) => {
    const ana = await fromKipitid("Ana");
    const bo = await fromKipitid("Bo");
    await befriend(ana, bo);
    await open(ana, "Bo");
    const { id } = await orchard(bo, ana);
    expect((await bo.request.post("/api/channels", { data: { community_id: id, kind: "voice", name: "lounge" } })).ok()).toBeTruthy();
    await bo.goto(`/c/${id}`);
    await bo.getByRole("button", { name: "Join lounge" }).click();
    const bar = bo.getByRole("region", { name: "Voice call" });
    await expect(bar).toContainText("Connected");
    await bar.getByRole("button", { name: "Mute" }).click();
    await openSettings(bo);
    await bar.getByRole("button", { name: "Microphone" }).click();
    await expect(bo.getByRole("dialog", { name: "Microphone" })).toBeVisible();
    await ana.getByRole("button", { name: "Call Bo" }).click();
    await incoming(bo).getByRole("button", { name: "Answer" }).click();
    await expect(bo.getByRole("heading", { name: "Ana", level: 2 })).toBeVisible();
    await expect(controls(bo).getByRole("button", { name: "Mute" })).toHaveAttribute("aria-pressed", "true");
    await expect.poll(() => person(ana, "Bo").getAttribute("aria-label")).toBe("Bo, muted");
  });

  test("a call declined says so, and one answered shows both, at phone size", async ({ fromKipitid }) => {
    const long = "Bartholomew Featherstonehaugh-Cholmondeley";
    const ana = await fromKipitid("Ana");
    const bo = await fromKipitid(long);
    for (const p of [ana, bo]) await p.setViewportSize({ width: 390, height: 844 });
    await befriend(ana, bo);
    await open(ana, long);
    const callBo = ana.getByRole("button", { name: `Call ${long}` });
    await callBo.click();
    await expect(controls(ana).getByRole("button", { name: "Leave voice" })).toBeInViewport();
    await expect(ana.getByRole("textbox", { name: `Message ${long}` })).toBeInViewport();
    const plain = await ana.getByRole("region", { name: `Call with ${long}` }).evaluate((el) => getComputedStyle(el).borderBottomColor);
    await incoming(bo).getByRole("button", { name: "Decline" }).click();
    await expect(ana.getByRole("alert")).toContainText("They declined the call.");
    expect(await ana.getByRole("alert").evaluate((el) => getComputedStyle(el).borderBottomColor), "not an error's red").toBe(plain);
    await ana.getByRole("button", { name: "Dismiss" }).click();
    await callBo.click();
    await incoming(bo).getByRole("button", { name: "Answer" }).click();
    for (const name of [long, "Ana"]) await expect(person(ana, name)).toBeInViewport({ ratio: 1 });
  });
});
