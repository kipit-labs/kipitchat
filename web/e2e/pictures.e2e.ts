import { readFileSync, rmSync } from "node:fs";
import type { Locator, Page } from "@playwright/test";

import { befriend, expect, openActions, test } from "./fixtures";

const ICON = readFileSync("public/icon-192.png");
const png = { name: "garden.png", mimeType: "image/png", buffer: ICON };

/** Ana's community with Bo in it, both on its #general; returns the channel's id. */
async function together(page: Page, bo: Page): Promise<string> {
  const c = await (await page.request.post("/api/communities", { data: { name: "Garden" } })).json();
  const { channels } = await (await page.request.get(`/api/communities/${c.id}`)).json();
  const { code } = await (await page.request.post(`/api/communities/${c.id}/invites`, { data: {} })).json();
  expect((await bo.request.post(`/api/invites/${code}`)).ok(), "join").toBeTruthy();
  for (const p of [page, bo]) {
    await p.goto(`/c/${c.id}/${channels[0].id}`);
    await expect(p.getByRole("heading", { name: "general", level: 2 })).toBeVisible();
  }
  return channels[0].id;
}

const composer = (page: Page) => page.getByRole("textbox", { name: "Message #general" });
const chosen = (page: Page) => page.getByRole("img", { name: "Picture to send" });
const send = (page: Page) => page.getByRole("button", { name: "Send", exact: true });

async function pick(page: Page, file: { name: string; mimeType: string; buffer: Buffer }) {
  const chooser = page.waitForEvent("filechooser");
  await page.getByRole("button", { name: "Add a picture" }).click();
  await (await chooser).setFiles(file);
}

/** The size of the picture img shows, once it came. */
async function sizeOf(img: Locator) {
  await expect.poll(() => img.evaluate((i: HTMLImageElement) => i.complete && i.naturalWidth)).toBeTruthy();
  return img.evaluate((i: HTMLImageElement) => [i.naturalWidth, i.naturalHeight]);
}

/** A JPEG of w × h, drawn by the browser. */
const photo = async (page: Page, w: number, h: number) =>
  Buffer.from(
    await page.evaluate(
      ([w, h]) => {
        const c = document.createElement("canvas");
        [c.width, c.height] = [w!, h!];
        c.getContext("2d")!.fillRect(0, 0, w! / 2, h!);
        return c.toDataURL("image/jpeg").split(",")[1]!;
      },
      [w, h],
    ),
    "base64",
  );

// Ana picks a picture, takes it back, picks it again and sends it with a text. Bo sees it live, opens it, and replies
// to it; Ana rewrites its text, takes it away, then deletes it all.
test("people send pictures in a channel", async ({ page, account: _, bo, phone }) => {
  await together(page, bo);
  await expect(send(page)).toBeDisabled();
  await pick(page, png);
  await expect(chosen(page)).toBeVisible();
  expect(await sizeOf(chosen(page))).toEqual([192, 192]);
  await expect(composer(page)).toBeFocused();
  await page.getByRole("button", { name: "Remove the picture" }).click();
  await expect(chosen(page)).toBeHidden();
  await expect(send(page)).toBeDisabled();
  await pick(page, png);
  await composer(page).fill("First tomatoes");
  await send(page).click();
  await expect(chosen(page)).toBeHidden();
  await expect(composer(page)).toHaveValue("");

  const list = bo.getByRole("list", { name: "Messages in #general" });
  const picture = list.getByRole("img", { name: "Picture from Ana" });
  expect(await sizeOf(picture)).toEqual([192, 192]);
  const box = (await picture.boundingBox())!;
  expect([Math.round(box.width), Math.round(box.height)]).toEqual([192, 192]);
  await expect(list.getByText("First tomatoes")).toBeVisible();
  await expect(bo.getByRole("status").filter({ hasText: "Ana: Picture: First tomatoes" })).toBeAttached();

  // Larger, over the page, which it leaves as it was.
  await list.getByRole("button", { name: "Picture from Ana", exact: true }).click();
  const large = bo.getByRole("dialog", { name: "Picture from Ana" });
  expect(await sizeOf(large.getByRole("img"))).toEqual([192, 192]);
  await large.getByRole("button", { name: "Close" }).click();
  await expect(large).toBeHidden();

  await openActions(bo.getByRole("button", { name: /^Actions on Ana's message at .*: Picture: First tomatoes$/ }));
  await bo.getByRole("menuitem", { name: "Reply" }).click();
  await bo.getByRole("textbox", { name: "Message #general" }).fill("Lovely");
  await send(bo).click();
  const mine = page.getByRole("list", { name: "Messages in #general" });
  await expect(mine.getByRole("button", { name: "In reply to Ana: Picture: First tomatoes" })).toBeVisible();

  // Its text can go: the picture says enough.
  await openActions(page.getByRole("button", { name: /^Actions on Ana's message/ }));
  await page.getByRole("menuitem", { name: "Edit" }).click();
  await expect(page.getByRole("button", { name: "Add a picture" })).toBeHidden();
  await composer(page).fill("");
  await page.getByRole("button", { name: "Save" }).click();
  await expect(list.getByRole("button", { name: "In reply to Ana: Picture", exact: true })).toBeVisible();
  await expect(picture).toBeVisible();
  if (phone) expect(await bo.evaluate(() => document.documentElement.scrollWidth <= innerWidth), "no sideways scroll").toBe(true);

  const src = (await picture.getAttribute("src"))!;
  expect((await bo.request.get(src)).status()).toBe(200);
  await openActions(page.getByRole("button", { name: /^Actions on Ana's message/ }));
  await page.getByRole("menuitem", { name: "Delete" }).click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Delete" }).click();
  await expect(picture).toHaveCount(0);
  expect((await bo.request.get(src)).status()).toBe(404);
});

// A picture pasted, or dropped anywhere on the page, waits in the composer; a text pasted with a picture of it doesn't, and
// what isn't a picture waits as a file. One too large is refused, and the notice doesn't keep the next from being sent.
test("pictures are pasted and dropped", async ({ page, account: _, bo }) => {
  await together(page, bo);
  const give = (kind: "paste" | "drop", type: string, text = "", more = 0) =>
    page.evaluate(
      ([kind, type, text, b64, more]) => {
        const data = new DataTransfer();
        if (text) data.setData("text/plain", text);
        data.items.add(new File([Uint8Array.from(atob(b64!), (c) => c.charCodeAt(0)), new Uint8Array(more)], "a", { type }));
        const e =
          kind === "paste"
            ? new ClipboardEvent("paste", { clipboardData: data, bubbles: true, cancelable: true })
            : new DragEvent("drop", { dataTransfer: data, bubbles: true, cancelable: true });
        (kind === "paste" ? document.activeElement! : document.querySelector("h2")!).dispatchEvent(e);
        return e.defaultPrevented;
      },
      [kind, type, text, ICON.toString("base64"), more] as const,
    );
  await composer(page).focus();
  expect(await give("paste", "image/png", "a cell")).toBe(false);
  await expect(chosen(page)).toBeHidden();
  expect(await give("paste", "image/png")).toBe(true);
  await expect(chosen(page)).toBeVisible();
  await page.getByRole("button", { name: "Remove the picture" }).click();

  expect(await give("drop", "application/pdf")).toBe(true); // else the browser opens it in place of the app
  await expect(page.getByRole("button", { name: "Remove the file" })).toBeVisible();
  await expect(chosen(page)).toBeHidden();
  expect(await give("drop", "image/png", "", 10 << 20)).toBe(true);
  await expect(page.getByText("A picture can be 10 MB at most.")).toBeVisible();
  expect(await give("drop", "image/png")).toBe(true);
  await expect(chosen(page)).toBeVisible();
  await send(page).click();
  await expect(bo.getByRole("img", { name: "Picture from Ana" })).toBeVisible();
});

// A phone's photo shows upright, without where it was taken, and a large one is made smaller first; the server's
// refusal says why, and leaves the picture to be sent.
test("photos show upright and small enough", async ({ page, account: _, bo }) => {
  const channel = await together(page, bo);
  const small = await photo(page, 60, 40);
  // EXIF: lying on its side (orientation 6), and a text where a position would be
  const exif = Buffer.concat([
    Buffer.from("ffe1002845786966000049492a0008000000010012010300010000000600000000000000", "hex"),
    Buffer.from("48.85N"),
  ]);
  await pick(page, { name: "a.jpg", mimeType: "image/jpeg", buffer: Buffer.concat([small.subarray(0, 2), exif, small.subarray(2)]) });
  await expect(chosen(page)).toBeVisible();
  await send(page).click();
  const pictures = bo.getByRole("list", { name: "Messages in #general" }).getByRole("img", { name: "Picture from Ana" });
  expect(await sizeOf(pictures)).toEqual([40, 60]);
  const box = (await pictures.boundingBox())!;
  expect([Math.round(box.width), Math.round(box.height)]).toEqual([40, 60]);
  expect((await (await bo.request.get((await pictures.getAttribute("src"))!)).body()).includes("48.85N")).toBe(false);

  await expect(chosen(page)).toBeHidden();
  await pick(page, { name: "b.jpg", mimeType: "image/jpeg", buffer: await photo(page, 3200, 1600) });
  await expect(chosen(page)).toBeVisible();
  await send(page).click();
  await expect(pictures).toHaveCount(2);
  expect(await sizeOf(pictures.nth(1))).toEqual([2560, 1280]);

  await expect(chosen(page)).toBeHidden();
  await pick(page, { name: "c.png", mimeType: "image/png", buffer: Buffer.from("not a picture") });
  await send(page).click();
  await expect(page.getByText("This isn't a picture that can be sent")).toBeVisible();
  await expect(chosen(page)).toBeAttached();

  // The two other types, as the server leaves them, are drawn too.
  for (const [type, b64] of [
    ["image/webp", "UklGRhoAAABXRUJQVlA4TA0AAAAvAAAAEAcQERGIiP4HAA=="],
    ["image/gif", "R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7"],
  ] as const) {
    const res = await page.request.post(`/api/channels/${channel}/pictures`, {
      multipart: { message: JSON.stringify({ nonce: crypto.randomUUID(), body: type }), picture: { name: "a", mimeType: type, buffer: Buffer.from(b64, "base64") } },
    });
    expect(res.status(), type).toBe(201);
  }
  await expect(pictures).toHaveCount(4);
  for (const i of [2, 3]) expect(await sizeOf(pictures.nth(i))).toEqual([1, 1]);
});

// Opened, a picture is as large as the screen lets it, and never larger than it is.
test("a picture opens as large as the screen", async ({ page, account: _, bo, phone }) => {
  await together(page, bo);
  const list = page.getByRole("list", { name: "Messages in #general" });
  const sizes = [];
  for (const [i, [w, h]] of ([[1200, 800], [300, 1800], [60, 40]] as const).entries()) {
    await pick(page, { name: "a.jpg", mimeType: "image/jpeg", buffer: await photo(page, w, h) });
    await send(page).click();
    const shown = list.getByRole("button", { name: "Picture from Ana", exact: true });
    await expect(shown).toHaveCount(i + 1);
    await shown.last().click();
    const dialog = page.getByRole("dialog", { name: "Picture from Ana" });
    await sizeOf(dialog.getByRole("img"));
    await dialog.evaluate((el) => Promise.all(el.getAnimations().map((a) => a.finished))); // it grows as it opens
    const box = (await dialog.getByRole("img").boundingBox())!;
    const around = (await dialog.boundingBox())!;
    expect(around.x).toBeGreaterThanOrEqual(0);
    expect(Math.abs(box.width / box.height - w / h)).toBeLessThan(0.02);
    sizes.push([Math.round(box.width), Math.round(box.height)]);
    await page.keyboard.press("Escape");
    await expect(dialog).toBeHidden();
  }
  const [wide, high, small] = sizes;
  const screen = page.viewportSize()!;
  // Up to the dialog's margins and its title.
  if (phone) expect(wide![0]).toBeGreaterThan(screen.width - 40);
  else expect(wide![1]).toBeGreaterThan(screen.height * 0.9 - 70);
  expect(high![1]).toBeGreaterThan(screen.height * 0.9 - 70);
  expect(small).toEqual([60, 40]);
});

test("friends send each other pictures; one that doesn't come says so", async ({ fromKipitid }) => {
  const ana = await fromKipitid("Ana");
  const bo = await fromKipitid("Bo");
  await befriend(ana, bo);
  await ana.getByRole("list", { name: "Messages", exact: true }).getByRole("link", { name: "Bo" }).click();
  await expect(ana.getByRole("heading", { name: "Bo", level: 2 })).toBeVisible();
  await pick(ana, png);
  await send(ana).click();
  const picture = ana.getByRole("img", { name: "Picture from Ana" });
  expect(await sizeOf(picture)).toEqual([192, 192]);
  // Its file lost, as by a backup without it.
  rmSync(`e2e-data/pictures/${(await picture.getAttribute("src"))!.split("/").at(-1)}`);
  await bo.getByRole("list", { name: "Messages", exact: true }).getByRole("link", { name: /^Ana/ }).click();
  await expect(bo.getByText("Picture unavailable")).toBeVisible();
});
