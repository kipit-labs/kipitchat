import type { Page } from "@playwright/test";

import { befriend, expect, joinArchive, say, test } from "./fixtures";

const userId = async (page: Page): Promise<string> => (await (await page.request.get("/api/auth/state")).json()).user.id;
const sheet = (page: Page) => page.getByRole("dialog", { name: /^Search in / });
const results = (page: Page) => sheet(page).getByRole("list", { name: "Messages found" }).getByRole("button");

async function search(page: Page, words: string) {
  if (!(await sheet(page).isVisible())) await page.getByRole("button", { name: "Search messages" }).click();
  await sheet(page).getByRole("searchbox", { name: "Words to find" }).fill(words);
  await sheet(page).getByRole("button", { name: "Search", exact: true }).click();
}

// Bo looks for what the admin said long ago in another channel: it opens there, far above what the channel shows, and one
// button leads back to the newest. The sheet keeps its results for the next one, and says when one is gone.
test("a message found opens in its channel, however old, and the newest are one tap away", async ({ page, account: _, bo }) => {
  const { id, plums, apples } = await joinArchive(page, bo);
  const unique = crypto.randomUUID().replaceAll("-", ""); // other runs write there too

  await bo.goto(`/c/${id}/${apples}`);
  await search(bo, "cherries");
  await expect(sheet(bo).getByText("No message has these words")).toBeVisible();
  await search(bo, "PRUNE mures");
  await expect(sheet(bo).getByText("No message has these words")).toBeVisible(); // only the last word may be begun
  await search(bo, "prunes MUR");
  await expect(sheet(bo).getByText("1 message found")).toBeVisible();
  await expect(results(bo)).toContainText("Admin#plums");
  await expect(results(bo).locator("mark")).toHaveText(["prunes", "mûres"]);
  await search(bo, "prun");
  await expect(results(bo)).toHaveCount(2);
  await results(bo).nth(1).click();

  await expect(sheet(bo)).toBeHidden();
  await expect(bo.getByRole("heading", { name: "plums", level: 2 })).toBeVisible();
  const list = bo.getByRole("list", { name: "Messages in #plums" });
  const old = list.getByRole("listitem").filter({ hasText: "Les prunes sont mûres" });
  await expect(old).toBeInViewport();
  await expect(old).toBeFocused();
  await expect(list.getByText("line 179", { exact: true })).toHaveCount(0);

  // What comes in meanwhile waits at the end.
  await say(page, plums, `picked ${unique}`);
  await bo.getByRole("button", { name: "Back to the newest" }).click();
  // The first: a test running beside this one may reply to it, quoting it.
  await expect(list.getByText(`picked ${unique}`, { exact: true }).first()).toBeInViewport();
  await expect(bo.getByRole("button", { name: "Back to the newest" })).toHaveCount(0);

  // The other result, in the channel open already; then one deleted since the search.
  await bo.getByRole("button", { name: "Search messages" }).click();
  await results(bo).nth(0).click();
  await expect(list.getByRole("listitem").filter({ hasText: "more prunes to pick" })).toBeFocused();
  await bo.reload();
  await expect(list.getByRole("listitem").filter({ hasText: "more prunes to pick" })).toBeInViewport();
  await search(bo, unique);
  await expect(results(bo)).toHaveCount(1);
  const gone = (await (await page.request.get(`/api/search?in=${id}&q=${unique}`)).json())[0].id;
  expect((await page.request.delete(`/api/channels/${plums}/messages/${gone}`)).ok()).toBeTruthy();
  await results(bo).click();
  await expect(bo.getByText("This message was deleted")).toBeVisible();
});

// A message found at the end of a channel, a reply here, opens with the page where it was: only the list scrolls.
test("a message found at the end leaves the page in place", async ({ page, account: _, bo }) => {
  const { id, plums, apples } = await joinArchive(page, bo);
  const unique = crypto.randomUUID().replaceAll("-", "");
  const last = (await (await page.request.get(`/api/channels/${plums}/messages`)).json()).at(-1).id;
  const reply = { nonce: unique, body: `jam ${unique}`, reply_to: last };
  expect((await page.request.post(`/api/channels/${plums}/messages`, { data: reply })).ok()).toBeTruthy();
  await bo.goto(`/c/${id}/${apples}`);
  await search(bo, unique);
  await results(bo).click();
  await expect(bo.getByRole("list", { name: "Messages in #plums" }).getByRole("listitem").filter({ hasText: unique })).toBeFocused();
  await expect(bo.getByRole("heading", { name: "plums", level: 2 })).toBeInViewport();
});

// The message replied to is far above what is loaded: its quote loads around it.
test("the quote of an old message leads to it", async ({ page, account: _, bo }) => {
  const { id, plums } = await joinArchive(page, bo);
  const path = `/api/channels/${plums}/messages`;
  let old: { id: string; body: string }[] = await (await page.request.get(path)).json();
  while (!old.some((m) => m.body === "line 21")) old = await (await page.request.get(`${path}?before=${old[0]!.id}`)).json();
  const unique = crypto.randomUUID();
  const data = { nonce: unique, body: unique, reply_to: old.find((m) => m.body === "line 21")!.id };
  expect((await page.request.post(path, { data })).ok()).toBeTruthy();
  await page.goto(`/c/${id}/${plums}`);
  const list = page.getByRole("list", { name: "Messages in #plums" });
  // Every test shares the channel: others answer these messages too, and quote them.
  const quote = list.getByRole("listitem").filter({ hasText: unique }).getByRole("button", { name: "In reply to Admin: line 21" });
  await quote.click();
  const original = list.getByRole("listitem").filter({ has: page.getByText("line 21", { exact: true }), hasNot: page.getByRole("button", { name: /^In reply to/ }) });
  await expect(original).toBeFocused();
  await expect(original).toBeInViewport();
  await page.getByRole("button", { name: /^Back to the newest/ }).click();
  await expect(quote).toBeInViewport();
});

test("a search shows older results on request, and folds those of someone blocked", async ({ admin, bo }) => {
  const { id, apples } = await joinArchive(bo);
  await bo.goto(`/c/${id}/${apples}`);
  await search(bo, "apple");
  await expect(sheet(bo).getByText("The 25 newest messages found")).toBeVisible();
  await expect(results(bo).first()).toContainText("apple 29");
  await sheet(bo).getByRole("button", { name: "Show older ones" }).click();
  await expect(sheet(bo).getByText("30 messages found")).toBeVisible();
  await expect(results(bo).last()).toContainText("apple 0");

  expect((await bo.request.put(`/api/social/blocks/${await userId(admin)}`)).ok()).toBeTruthy();
  await bo.reload();
  await search(bo, "apple 7");
  await expect(results(bo)).toHaveCount(1);
  await expect(results(bo)).toContainText("Message from someone you blocked");
  await expect(results(bo)).not.toContainText(/apple \d/);
});

test("a private conversation is searched on its own", async ({ fromKipitid }) => {
  const ana = await fromKipitid("Ana");
  const bo = await fromKipitid("Bo");
  await befriend(ana, bo);
  const { channel_id } = await (await ana.request.put(`/api/directs/${await userId(bo)}`)).json();
  await say(ana, channel_id, "the key is under the pot");
  await bo.goto(`/d/${channel_id}`);
  await search(bo, "key");
  await expect(results(bo)).toHaveCount(1);
  await results(bo).click();
  await expect(bo.getByRole("list", { name: "Messages with Ana" }).getByRole("listitem").filter({ hasText: "under the pot" })).toBeFocused();
});
