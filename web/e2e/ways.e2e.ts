import type { Page, Route } from "@playwright/test";

import { expect, home, mainNav, openTab, orchard, test } from "./fixtures";

const channels = (page: Page) => page.getByRole("navigation", { name: "Channels", exact: true });
const make = async (page: Page, community: string, kind: string, name: string) =>
  ((await (await page.request.post("/api/channels", { data: { community_id: community, kind, name } })).json()) as { id: string }).id;

// On phones Back stays at the top of a page, wherever it is scrolled to, and leads one level up.
test("back stays in reach and leads one level up", async ({ admin: page, phone }) => {
  const { id } = await (await page.request.post("/api/communities", { data: { name: "Orchard" } })).json();
  await page.goto(`/c/${id}/settings`);
  await page.getByRole("button", { name: "Delete community" }).scrollIntoViewIfNeeded();
  const community = page.getByRole("main").getByRole("link", { name: "Orchard" });
  await expect(community).toBeInViewport();
  await community.click();
  await expect(channels(page)).toBeVisible();
  const back = page.getByRole("main").getByRole("link", { name: "Back", exact: true });

  await page.goto("/admin");
  await expect(page.getByRole("heading", { name: "People", level: 1 })).toBeVisible();
  if (!phone) return expect(back).toBeHidden(); // the rail is there
  await openTab(page, "Audit log", "Admin");
  await expect(page.getByRole("heading", { name: "Audit log", level: 1 })).toBeVisible();
  await back.click();
  await expect(home(page)).toBeFocused();
  await page.request.delete(`/api/communities/${id}`);
});

// Text channels then voice ones, each list in its order, as the community shows them.
test("channels are arranged as the community lists them", async ({ page, account: _, bo }) => {
  const { id } = await orchard(page, bo);
  await make(page, id, "voice", "lounge");
  await make(page, id, "text", "plums");
  await page.goto(`/c/${id}/settings?tab=channels`);
  const text = page.getByRole("list", { name: "Text channels" }).getByRole("listitem");
  const voice = page.getByRole("list", { name: "Voice channels" }).getByRole("listitem");
  await expect(text).toHaveText(["general", "plums"]);
  await expect(voice).toHaveText(["lounge"]);

  const heard = page.getByRole("status").filter({ hasText: /plums/ });
  await page.getByRole("button", { name: "Move plums" }).focus();
  await page.keyboard.press("Space");
  await expect(heard).toHaveText(/position 2 of 2/);
  await expect(async () => {
    await page.keyboard.press("ArrowUp");
    await expect(heard).toHaveText("plums moved to position 1 of 2.", { timeout: 500 });
  }).toPass();
  const saved = page.waitForResponse((r) => r.url().endsWith("/channels/order") && r.ok());
  await page.keyboard.press("Space");
  await saved;
  await expect(text).toHaveText(["plums", "general"]);
  await page.goto(`/c/${id}`);
  await expect(channels(page).getByRole("listitem")).toHaveText(["plums", "general", "lounge"]);
});

// An address to a channel that is gone, or that isn't for you, says so and leads back to the community.
test("an unknown channel says so, with a way out", async ({ page, account: _, bo }) => {
  const { id } = await orchard(page, bo);
  await page.goto(`/c/${id}/nope`);
  await expect(page.getByRole("heading", { name: "Channel not found", level: 2 })).toBeVisible();
  await page.getByRole("link", { name: "Open Orchard" }).click();
  await expect(channels(page).getByRole("link", { name: "general" })).toBeVisible();
  await expect(page.getByRole("heading", { name: "Channel not found" })).toHaveCount(0);
});

// From 768px the rail, the channels and the open channel sit side by side, the members still behind their button.
test("a tablet has the channels beside the open one", async ({ page, account: _, bo }) => {
  const { id } = await orchard(page, bo);
  await page.setViewportSize({ width: 768, height: 1024 });
  await page.goto(`/c/${id}`);
  await expect(page.getByRole("heading", { name: "general", level: 2 })).toBeVisible();
  await expect(channels(page)).toBeVisible();
  await expect(mainNav(page)).toBeVisible();
  await expect(page.getByRole("link", { name: "Back to channels" })).toBeHidden();
  await expect(page.getByRole("complementary", { name: "Members" })).toBeHidden();
  await page.getByRole("button", { name: "Members" }).click();
  await expect(page.getByRole("dialog", { name: "Members" }).getByText("Owner")).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth - innerWidth)).toBeLessThanOrEqual(0);
  await page.keyboard.press("Escape");
  await page.setViewportSize({ width: 767, height: 1024 });
  await expect(channels(page)).toBeHidden();
});

test.describe("slow", () => {
  test.use({ serviceWorkers: "block" }); // page.route sees the requests

  test("a community loads with its columns in place", async ({ page, account: _, bo, phone }) => {
    const { id, general } = await orchard(page, bo);
    let answer = () => {};
    const held = new Promise<void>((resolve) => (answer = resolve));
    const hold = async (route: Route) => {
      await held;
      await route.continue();
    };
    await page.route(`**/api/communities/${id}`, hold);
    await page.goto(`/c/${id}/${general}`);
    await expect(page.getByRole("status", { name: "Loading" })).toBeAttached();
    await expect(channels(page)).toBeVisible({ visible: !phone });
    await expect(page.getByRole("complementary", { name: "Members" })).toBeVisible({ visible: !phone });
    const at = phone ? null : await channels(page).boundingBox();
    answer();
    await expect(page.getByRole("heading", { name: "general", level: 2 })).toBeVisible();
    if (at) expect((await channels(page).boundingBox())!.width).toBe(at.width);
  });
});
