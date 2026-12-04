import { DatabaseSync } from "node:sqlite";
import type { Page } from "@playwright/test";

import { expect, test } from "./fixtures";

// docs/design.md, Memory budgets: a channel of 10 000 messages, scrolled to the top and back, keeps the JS heap under
// 60 MB. Chromium only: the heap performance.memory reports, read exactly through the DevTools protocol after a GC.
test.skip(({ browserName }) => browserName !== "chromium", "the heap is read through Chromium's DevTools protocol");

const total = 10_000;
const budget = 60 * 1024 * 1024;
const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ";

/** A ULID of time ms, ordered like the server's (internal/ids), random part from i. */
function ulid(ms: number, i: number): string {
  let time = "";
  for (let n = ms, k = 0; k < 10; k++, n = Math.floor(n / 32)) time = crockford[n % 32] + time;
  let rand = "";
  for (let n = i, k = 0; k < 16; k++, n = Math.floor(n / 32)) rand = crockford[n % 32] + rand;
  return time + rand;
}

/** Writes count messages of author's into channel, straight into the running server's database, older than now. */
function seed(channel: string, author: string, count: number) {
  const db = new DatabaseSync("e2e-data/kipitchat.db", { timeout: 10_000 });
  const insert = db.prepare("INSERT INTO messages (id, channel_id, author_id, nonce, body, created_at) VALUES (?, ?, ?, ?, ?, ?)");
  const start = Date.now() - count * 60_000;
  db.exec("BEGIN");
  for (let i = 0; i < count; i++) {
    const at = start + i * 60_000;
    const body = `seed ${String(i).padStart(5, "0")}: what a **lovely** day for the _garden_, see https://example.com/${i} and \`code\``;
    insert.run(ulid(at, i), channel, author, `seed-${i}`, body, new Date(at).toISOString().replace("T", " ").replace("Z", "+00:00"));
  }
  db.exec("COMMIT");
  db.close();
}

const usedHeap = async (page: Page) => {
  const cdp = await page.context().newCDPSession(page);
  await cdp.send("HeapProfiler.collectGarbage");
  const { usedSize } = await cdp.send("Runtime.getHeapUsage");
  await cdp.detach();
  return usedSize;
};

test("a channel of 10 000 messages stays under the client's memory budget", async ({ page, account: _ }) => {
  test.setTimeout(180_000);
  const c = await (await page.request.post("/api/communities", { data: { name: "Archive" } })).json();
  const { channels } = await (await page.request.get(`/api/communities/${c.id}`)).json();
  const { user } = await (await page.request.get("/api/auth/state")).json();
  seed(channels[0].id, user.id, total);

  await page.goto(`/c/${c.id}/${channels[0].id}`);
  const list = page.getByRole("list", { name: "Messages in #general" });
  const box = list.locator("..");
  const seen = (i: number) => list.getByText(`seed ${String(i).padStart(5, "0")}:`);
  await expect(seen(total - 1)).toBeVisible();

  // Scrolls to an end, again as each page comes, until message i shows.
  const scrollTo = async (end: "top" | "bottom", i: number) => {
    const text = `seed ${String(i).padStart(5, "0")}:`;
    await box.evaluate(
      async (el, { top, text }) => {
        for (const until = Date.now() + 150_000; !el.textContent?.includes(text) && Date.now() < until; ) {
          el.scrollTo({ top: top ? 0 : el.scrollHeight });
          await new Promise((r) => setTimeout(r, 20));
        }
      },
      { top: end === "top", text },
    );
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
