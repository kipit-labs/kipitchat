import type { Page } from "@playwright/test";

import { ARCHIVED as total, expect, joinArchive, test } from "./fixtures";

// docs/design.md, Memory budgets: a channel of 10 000 messages, scrolled to the top and back, keeps the JS heap under
// 60 MB. Chromium only: the heap performance.memory reports, read exactly through the DevTools protocol after a GC.
test.skip(({ browserName }) => browserName !== "chromium", "the heap is read through Chromium's DevTools protocol");

const budget = 60 * 1024 * 1024;
const usedHeap = async (page: Page) => {
  const cdp = await page.context().newCDPSession(page);
  await cdp.send("HeapProfiler.collectGarbage");
  const { usedSize } = await cdp.send("Runtime.getHeapUsage");
  await cdp.detach();
  return usedSize;
};

test("a channel of 10 000 messages stays under the client's memory budget", async ({ page, account: _ }) => {
  test.setTimeout(480_000); // 400 pages to scroll through: 45 s on a laptop, over 3 minutes on a busy CI runner
  const { id, general } = await joinArchive(page);

  await page.goto(`/c/${id}/${general}`);
  // The list scrolls: it is where the messages are.
  const list = page.getByRole("list", { name: "Messages in #general" });
  const seen = (i: number) => list.getByText(`seed ${String(i).padStart(5, "0")}:`);
  await expect(seen(total - 1)).toBeVisible();

  // Scrolls to an end, again as each page comes, until message i shows.
  const scrollTo = async (end: "top" | "bottom", i: number) => {
    await expect
      .poll(
        async () => {
          await list.evaluate((el, top) => el.scrollTo({ top: top ? 0 : el.scrollHeight }), end === "top");
          return seen(i).count();
        },
        { timeout: 210_000, intervals: [20] },
      )
      .toBe(1);
    await expect(seen(i)).toBeVisible();
  };
  await scrollTo("top", 0);
  expect(await list.getByRole("listitem").count()).toBeLessThanOrEqual(200);
  await scrollTo("bottom", total - 1);
  expect(await list.getByRole("listitem").count()).toBeLessThanOrEqual(200);

  const used = await usedHeap(page);
  test.info().annotations.push({ type: "heap", description: `${(used / 1024 / 1024).toFixed(1)} MB` });
  console.log(`client heap after ${total} messages: ${(used / 1024 / 1024).toFixed(1)} MB`);
  expect(used).toBeLessThan(budget);
});
