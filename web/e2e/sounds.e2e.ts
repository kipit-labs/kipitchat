import type { Page } from "@playwright/test";

import { befriend, expect, openSettings, orchard, say, test } from "./fixtures";

/** Has page note the pitch of every note it starts, from its next load. */
async function listen(...pages: Page[]) {
  for (const p of pages)
    await p.addInitScript(() => {
      const w = window as unknown as { notes: number[] };
      w.notes = [];
      const { start } = OscillatorNode.prototype;
      OscillatorNode.prototype.start = function (at) {
        w.notes.push(Math.round(this.frequency.value));
        start.call(this, at);
      };
    });
}
/** The notes page started since last asked. */
const notes = (page: Page) => page.evaluate(() => (window as unknown as { notes: number[] }).notes.splice(0));

/** Waits for page to play these notes, and nothing else since last asked. */
async function hears(page: Page, ...want: number[]) {
  const got: number[] = [];
  await expect.poll(async () => got.push(...(await notes(page)))).toBeGreaterThanOrEqual(want.length);
  expect(got).toEqual(want);
}
/** A message's sound keeps the next ones silent for 2 s: waits for the end of it. */
const quiet = (page: Page) => page.evaluate(() => navigator.locks.request("kipitchat.chime", () => {}));

const JOIN = [523, 784];
const LEAVE = [784, 523];
const MESSAGE = [880];
const MENTION = [880, 1175];

const makes = async (page: Page, community_id: string, kind: "text" | "voice", name: string): Promise<string> =>
  (await (await page.request.post("/api/channels", { data: { community_id, kind, name } })).json()).id;
const controls = (page: Page) => page.getByRole("group", { name: "Call controls" });
const press = (page: Page, name: string) => controls(page).getByRole("button", { name, exact: true }).click();
const open = async (page: Page, path: string, name: string) => {
  await page.goto(path);
  await expect(page.getByRole("heading", { name, level: 2 })).toBeVisible();
};

test.describe("in a call", () => {
  test.skip(({ browserName }) => browserName !== "chromium", "WebKit has no fake microphone; the phones check voice on Safari");

  // Each hears their own joining, muting and leaving, and the other's joining and leaving, unless deafened.
  test("a voice channel is heard", async ({ page, account: _, bo }) => {
    await listen(page, bo);
    const { id } = await orchard(page, bo);
    const lounge = await makes(page, id, "voice", "lounge");
    for (const p of [page, bo]) await open(p, `/c/${id}/${lounge}`, "lounge");
    const people = (p: Page) => p.getByRole("list", { name: "In the channel" }).getByRole("listitem");

    await page.getByRole("button", { name: "Join voice" }).click();
    await hears(page, ...JOIN);
    await expect(people(bo)).toHaveCount(1);
    await bo.getByRole("button", { name: "Join voice" }).click();
    await hears(bo, ...JOIN); // his own alone: Ana was there already, and he wasn't in when she came
    await hears(page, ...JOIN);

    await press(bo, "Mute");
    await hears(bo, 440);
    await press(bo, "Mute");
    await hears(bo, 660);
    await expect(people(page).filter({ hasText: "Bo" })).toHaveAttribute("aria-label", /^Bo(, talking)?$/);
    await press(bo, "Leave voice");
    await hears(bo, ...LEAVE);
    await hears(page, ...LEAVE);

    // Deafened, she hears no one come nor go: only her own headphones.
    await press(page, "Deafen");
    await hears(page, 440, 440);
    await bo.getByRole("button", { name: "Join voice" }).click();
    await expect(people(page)).toHaveCount(2);
    await hears(bo, ...JOIN);
    await press(bo, "Leave voice");
    await expect(people(page)).toHaveCount(1);
    await press(page, "Deafen");
    await hears(page, 660, 660);

    // Switched off, from the call's controls.
    await press(page, "Microphone");
    await page.getByRole("dialog", { name: "Microphone" }).getByRole("checkbox", { name: "Sounds" }).click();
    await page.keyboard.press("Escape");
    await press(page, "Mute");
    await press(page, "Leave voice");
    await expect(page.getByRole("button", { name: "Join voice" })).toBeVisible();
    expect(await notes(page)).toEqual([]);
  });

  // The socket lost and back: who left meanwhile isn't heard leaving, nor who stayed coming.
  test("a connection lost is heard, not what its coming back tells", async ({ page, account: _, bo, admin }) => {
    let drop = () => Promise.resolve();
    let back = () => {};
    let gate = Promise.resolve();
    await page.routeWebSocket(/\/api\/ws$/, async (ws) => {
      await gate;
      const server = ws.connectToServer();
      drop = async () => {
        gate = new Promise((resolve) => (back = resolve));
        await server.close();
        await ws.close({ code: 4000 });
      };
    });
    // The list of who is there comes after the call is back.
    let list = () => {};
    let listed = Promise.resolve();
    await page.route(/\/api\/communities\/[^/]+\/voice$/, async (route) => {
      await listed;
      await route.continue();
    });
    await listen(page);
    const { id } = await orchard(page, bo);
    const { code } = await (await page.request.post(`/api/communities/${id}/invites`, { data: {} })).json();
    expect((await admin.request.post(`/api/invites/${code}`)).ok()).toBeTruthy();
    const lounge = await makes(page, id, "voice", "lounge");
    for (const p of [bo, admin, page]) {
      await open(p, `/c/${id}/${lounge}`, "lounge");
      await p.getByRole("button", { name: "Join voice" }).click();
      await expect(controls(p).getByRole("button", { name: "Leave voice" })).toBeVisible();
    }
    const people = (p: Page) => p.getByRole("list", { name: "In the channel" }).getByRole("listitem");
    await expect(people(page)).toHaveCount(3);
    await hears(page, ...JOIN);
    await drop();
    await hears(page, 659, 554, 440);
    await press(bo, "Leave voice");
    await expect(people(admin)).toHaveCount(1); // the admin, Ana's call having gone with her socket
    listed = new Promise((resolve) => (list = resolve));
    back();
    await expect(page.getByText("Reconnecting…")).toHaveCount(0);
    list();
    await expect(people(page)).toHaveCount(2);
    await press(page, "Mute");
    await hears(page, 440);
  });

  // Ana hears it ring at Bo's until he answers, or declines, which ends her call.
  test("calling someone rings softly until they answer or decline", async ({ fromKipitid }) => {
    const ana = await fromKipitid("Ana");
    const bo = await fromKipitid("Bo");
    await befriend(ana, bo);
    await listen(ana, bo);
    await bo.goto("/settings");
    await ana.goto("/");
    await ana.getByRole("list", { name: "Messages", exact: true }).getByRole("link", { name: "Bo" }).click();
    await ana.getByRole("button", { name: "Call Bo" }).click();
    await hears(ana, ...JOIN, 440, 554);
    await expect.poll(async () => (await notes(bo)).slice(0, 2)).toEqual([660, 880]);
    const incoming = bo.getByRole("region", { name: "Incoming call" });
    await incoming.getByRole("button", { name: "Decline" }).click();
    await expect(ana.getByRole("alert")).toContainText("They declined the call.");
    await expect.poll(async () => (await notes(ana)).slice(-2)).toEqual([440, 349]);

    await ana.getByRole("button", { name: "Call Bo" }).click();
    await hears(ana, ...JOIN, 440, 554);
    await incoming.getByRole("button", { name: "Answer" }).click();
    await expect.poll(async () => (await notes(ana)).slice(-2)).toEqual(JOIN);
    await expect.poll(async () => (await notes(bo)).slice(-2)).toEqual(JOIN);
    await press(bo, "Leave voice");
    await hears(bo, ...LEAVE);
    await hears(ana, ...LEAVE);
  });
});

// Ana has two tabs: one of them sounds a mention, neither what is said in a channel one of them shows, nor in one she
// silenced.
test("a mention is heard once, where it isn't on screen", async ({ page, account: _, bo }) => {
  const { id, general } = await orchard(page, bo);
  const plums = await makes(page, id, "text", "plums");
  const other = await page.context().newPage();
  await listen(page, other);
  await open(page, `/c/${id}/${general}`, "general");
  await other.goto("/");
  await openSettings(other);
  const both = async () => [...(await notes(page)), ...(await notes(other))];
  /** One mention sounds, in either tab; then the next one may. */
  const mentioned = async () => {
    const got: number[] = [];
    await expect.poll(async () => got.push(...(await both()))).toBeGreaterThan(0);
    await quiet(page);
    expect([...got, ...(await both())]).toEqual(MENTION);
  };

  await say(bo, general, "@Ana on screen");
  await expect(page.getByText("@Ana on screen", { exact: true })).toBeVisible();
  await quiet(page);
  expect(await both(), "one tab shows it").toEqual([]);
  await say(bo, plums, "for everyone");
  await say(bo, plums, "@Ana elsewhere");
  await mentioned();

  // The tab goes to the background: its channel isn't on screen any more.
  await page.evaluate(() => {
    Object.defineProperty(document, "visibilityState", { get: () => "hidden" });
    document.dispatchEvent(new Event("visibilitychange"));
  });
  await say(bo, general, "@Ana in the background");
  await mentioned();

  // Silenced in the channel, then sounds off on this device, from the other tab.
  await page.getByRole("button", { name: "Notifications for #general" }).click();
  await page.getByRole("menuitemradio", { name: "Nothing", exact: true }).click();
  await expect(page.getByRole("menu")).toBeHidden();
  await say(bo, general, "@Ana silenced");
  await say(bo, plums, "@Ana not here");
  await mentioned();
  await other.getByRole("checkbox", { name: "Sounds" }).click();
  await say(bo, plums, "@Ana off");
  for (const p of [page, other]) await expect(p).toHaveTitle(/^\(5\) /); // it came: every mention but the first is unread
  expect(await both()).toEqual([]);
  await other.reload();
  await expect(other.getByRole("checkbox", { name: "Sounds" })).not.toBeChecked();
});

test("a private message is heard, unless its conversation is open", async ({ fromKipitid }) => {
  const ana = await fromKipitid("Ana");
  const bo = await fromKipitid("Bo");
  await befriend(ana, bo);
  await listen(ana, bo);
  await bo.goto("/");
  await bo.getByRole("list", { name: "Messages", exact: true }).getByRole("link", { name: "Ana" }).click();
  await expect(bo.getByRole("heading", { name: "Ana", level: 2 })).toBeVisible();
  const conversation = new URL(bo.url()).pathname.split("/").pop()!;
  await ana.goto("/settings");
  await expect(ana.getByRole("checkbox", { name: "Sounds" })).toBeChecked();
  await say(bo, conversation, "psst");
  await hears(ana, ...MESSAGE);
  await say(ana, conversation, "yes?");
  await expect(bo.getByText("yes?", { exact: true })).toBeVisible();
  expect(await notes(bo)).toEqual([]);
});
