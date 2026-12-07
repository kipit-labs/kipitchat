import type { Page } from "@playwright/test";

import { befriend, expect, mainNav, test } from "./fixtures";

const incoming = (page: Page) => page.getByRole("region", { name: "Incoming call" });
const controls = (page: Page) => page.getByRole("group", { name: "Call controls" });
const person = (page: Page, name: string) => page.getByRole("list", { name: "In the call" }).getByRole("listitem").filter({ hasText: name });

/** Opens the conversation with a friend, from the home page. */
async function open(page: Page, name: string) {
  await page.getByRole("list", { name: "Messages", exact: true }).getByRole("link", { name }).click();
  await expect(page.getByRole("heading", { name, level: 2 })).toBeVisible();
}

// The caller is a bare socket here: WebKit has no fake microphone, and the one called needs none to decline.
test("a friend's call rings on any page, and can be declined", async ({ fromKipitid }) => {
  const ana = await fromKipitid("Ana");
  const bo = await fromKipitid("Bo");
  await befriend(ana, bo);
  await open(ana, "Bo");
  await bo.goto("/settings");
  await expect(bo.getByRole("heading", { name: "Account", level: 1 })).toBeVisible();
  const ended = ana.evaluate(
    (channel_id) =>
      new Promise<string>((resolve) => {
        const ws = new WebSocket(`ws://${location.host}/api/ws`);
        ws.onopen = () => ws.send(JSON.stringify({ t: "voice.join", d: { channel_id } }));
        ws.onmessage = (e) => {
          const f = JSON.parse(e.data as string);
          if (f.t === "voice.end") resolve(f.d.code);
        };
      }),
    new URL(ana.url()).pathname.split("/").pop(),
  );
  await expect(incoming(bo).getByRole("alert")).toHaveText("Ana is calling you");
  await expect(incoming(bo).getByRole("button", { name: "Answer" })).toBeInViewport();
  await incoming(bo).getByRole("button", { name: "Decline" }).click();
  await expect(incoming(bo)).toBeHidden();
  expect(await ended).toBe("voice_declined");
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
    await incoming(bo).getByRole("button", { name: "Answer" }).click();
    await expect(bo.getByRole("heading", { name: "Ana", level: 2 })).toBeVisible();
    await expect(incoming(bo)).toBeHidden();
    await expect(ana.getByText("Calling Bo…")).toBeHidden();
    await expect(ana.getByRole("status").filter({ hasText: "Bo joined" })).toBeAttached();
    for (const [page, other] of [[ana, "Bo"], [bo, "Ana"]] as const)
      await expect.poll(() => person(page, other).getAttribute("aria-label"), { timeout: 15_000 }).toContain("talking");

    // Elsewhere, the bar leads back to it.
    await mainNav(ana).getByRole("link", { name: "Settings" }).click();
    await ana.getByRole("region", { name: "Voice call" }).getByRole("link", { name: /^Bo/ }).click();
    await expect(person(ana, "Bo")).toBeVisible();

    // Bo hangs up: Ana stays, Bo isn't rung again and can come back.
    await controls(bo).getByRole("button", { name: "Leave voice" }).click();
    await expect(person(ana, "Bo")).toHaveCount(0);
    await expect(bo.getByRole("button", { name: "Join the call" })).toBeVisible();
    await expect(incoming(bo)).toBeHidden();
    await controls(ana).getByRole("button", { name: "Leave voice" }).click();
    await expect(bo.getByRole("button", { name: "Call Ana" })).toBeVisible();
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
    await incoming(bo).getByRole("button", { name: "Decline" }).click();
    await expect(ana.getByRole("alert")).toContainText("They declined the call.");
    await ana.getByRole("button", { name: "Dismiss" }).click();
    await callBo.click();
    await incoming(bo).getByRole("button", { name: "Answer" }).click();
    for (const name of [long, "Ana"]) await expect(person(ana, name)).toBeInViewport({ ratio: 1 });
  });
});
