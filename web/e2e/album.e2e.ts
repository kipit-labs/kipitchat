import type { Page } from "@playwright/test";

import { add, expect, orchard, test } from "./fixtures";

// No service worker: it would answer the requests page.route changes.
test.use({ serviceWorkers: "block" });
test.afterEach(async ({ page }) => page.unrouteAll({ behavior: "ignoreErrors" }));

const day = (from: number) => new Date(Date.now() + from * 86_400_000).toISOString().slice(0, 10);
const trip = (id: string, name: string, from: number, to: number, album = true) => ({ id, name, starts: day(from), ends: day(to), album });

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

/** Ana in her #general, in these trips; added has where each photo put in an album went, and its size. */
async function inTrips(page: Page, bo: Page, trips: ReturnType<typeof trip>[]) {
  const added: { to: string; bytes: number; type?: string }[] = [];
  const answers: { status: number; json?: unknown }[] = [];
  // Playwright sees no file in WebKit's requests: the page says its size.
  await page.addInitScript(() => {
    const real = window.fetch;
    window.fetch = (to, init) => {
      return real(to, init?.body instanceof Blob ? { ...init, headers: { ...Object.fromEntries(new Headers(init.headers)), "x-bytes": String(init.body.size) } } : init);
    };
  });
  await page.route("**/api/trips", (r) => r.fulfill({ json: { url: "https://trips.example", trips } }));
  await page.route("**/api/trips/*/photos", async (r) => {
    const sent = r.request();
    added.push({ to: new URL(sent.url()).pathname.split("/")[3]!, bytes: Number(sent.headers()["x-bytes"]), type: sent.headers()["content-type"] });
    await r.fulfill(answers.shift() ?? { status: 204 });
  });
  const { id, general } = await orchard(page, bo);
  await page.goto(`/c/${id}/${general}`);
  return { added, answers };
}

async function pick(page: Page, buffer: Buffer, mimeType = "image/jpeg") {
  const chooser = page.waitForEvent("filechooser");
  await add(page, "Add a picture");
  await (await chooser).setFiles({ name: "lake.jpg", mimeType, buffer });
  await expect(page.getByRole("img", { name: "Picture to send" })).toBeVisible();
}
const send = (page: Page) => page.getByRole("button", { name: "Send", exact: true }).click();
const sent = (page: Page) => page.getByRole("button", { name: "Picture from Ana" });

// The message has a smaller copy, the album the photo as it was; only when asked, each time.
test("a photo goes in the trip's album too", async ({ page, account: _, bo }) => {
  const { added, answers } = await inTrips(page, bo, [trip("t1", "Belledonne weekend", -1, 1), trip("t0", "Only seen", -1, 1, false)]);
  const whole = await photo(page, 4000, 3000);
  const box = page.getByRole("checkbox", { name: "Also put it in the album of Belledonne weekend" });

  await pick(page, whole);
  await expect(box).not.toBeChecked();
  await send(page);
  await expect(sent(page)).toHaveCount(1);
  expect(added).toEqual([]);

  await pick(page, whole);
  await expect(box).not.toBeChecked();
  await page.getByText("Also put it in the album of Belledonne weekend").click();
  await expect(box).toBeChecked();
  answers.push({ status: 503, json: { error: "away", code: "album_unavailable" } });
  await send(page);
  await expect(sent(page)).toHaveCount(2); // the message goes whatever becomes of the album
  await expect(page.getByText("The photo isn't in the album of Belledonne weekend")).toBeVisible();
  await expect(page.getByText("kipitdocs isn't answering.")).toBeVisible();
  await page.getByRole("button", { name: "Try again" }).click();
  await expect(page.getByText("The photo is in the album of Belledonne weekend")).toBeVisible();
  const it = { to: "t1", bytes: whole.length, type: "image/jpeg" };
  expect(added).toEqual([it, it]);
});

test("of several trips, the closest is offered first", async ({ page, account: _, bo }) => {
  const { added } = await inTrips(page, bo, [trip("t1", "Lisbon", 60, 65), trip("t2", "Belledonne weekend", -4, -2), trip("t3", "Vercors", -90, -88)]);
  const small = await photo(page, 300, 200);
  await pick(page, small);
  const which = page.getByRole("combobox", { name: "Which trip" });
  await expect(which).toHaveText("Belledonne weekend");
  await page.getByRole("checkbox", { name: "Also put it in a trip's album" }).click();
  await which.click();
  await page.getByRole("option", { name: "Vercors" }).click();
  await send(page);
  await expect(page.getByText("The photo is in the album of Vercors")).toBeVisible();
  expect(added.map((a) => a.to)).toEqual(["t3"]);
});

// An album takes photos only, and there may be none to add to.
test("without an album for it, a picture isn't offered to one", async ({ page, account: _, bo }) => {
  await inTrips(page, bo, [trip("t1", "Belledonne weekend", -1, 1)]);
  await pick(page, Buffer.from("R0lGODlhAQABAIAAAAAAAP///yH5BAEAAAAALAAAAAABAAEAAAIBRAA7", "base64"), "image/gif");
  await expect(page.getByRole("checkbox")).toHaveCount(0);
  await page.getByRole("button", { name: "Remove the picture" }).click();
  await inTrips(page, bo, [trip("t1", "Only seen", -1, 1, false)]);
  await pick(page, await photo(page, 300, 200));
  await expect(page.getByRole("checkbox")).toHaveCount(0);
});
