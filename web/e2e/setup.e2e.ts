import { mkdir, writeFile } from "node:fs/promises";
import { DatabaseSync } from "node:sqlite";
import { expect, test, type Page } from "@playwright/test";

import { SETUP_TOKEN } from "../playwright.config";
import { ADMIN, ADMIN_STATE, ARCHIVE, ARCHIVED, home, mainNav, offline, PASSWORD } from "./fixtures";
import { totp } from "./totp";

const crockford = "0123456789ABCDEFGHJKMNPQRSTVWXYZ";

/** A ULID of time ms, ordered like the server's (internal/ids), random part from i. */
function ulid(ms: number, i: number): string {
  let time = "";
  for (let n = ms, k = 0; k < 10; k++, n = Math.floor(n / 32)) time = crockford[n % 32] + time;
  let rand = "";
  for (let n = i, k = 0; k < 16; k++, n = Math.floor(n / 32)) rand = crockford[n % 32] + rand;
  return time + rand;
}

/** Writes count messages of author's into channel, straight into the running server's database, older than now:
 * sending them is limited to a few a second. Only while nothing else runs: another writer than the server has its writes
 * fail (SQLITE_BUSY). */
function seed(channel: string, author: string, count: number, body: (i: number) => string) {
  const db = new DatabaseSync("e2e-data/kipitchat.db", { timeout: 10_000 });
  const insert = db.prepare("INSERT INTO messages (id, channel_id, author_id, nonce, body, created_at) VALUES (?, ?, ?, ?, ?, ?)");
  const start = Date.now() - count * 60_000;
  db.exec("BEGIN");
  for (let i = 0; i < count; i++) {
    const at = start + i * 60_000;
    insert.run(ulid(at, i), channel, author, `seed-${channel}-${i}`, body(i), new Date(at).toISOString().replace("T", " ").replace("Z", "+00:00"));
  }
  db.exec("COMMIT");
  db.close();
}

/** Makes the community the tests of long channels and of search share (fixtures.ts joinArchive). */
async function archive(page: Page) {
  const { id } = await (await page.request.post("/api/communities", { data: { name: "Archive" } })).json();
  const { channels } = await (await page.request.get(`/api/communities/${id}`)).json();
  const { code } = await (await page.request.post(`/api/communities/${id}/invites`, { data: {} })).json();
  const { user } = await (await page.request.get("/api/auth/state")).json();
  const channel = async (name: string) => (await (await page.request.post("/api/channels", { data: { community_id: id, name, kind: "text" } })).json()).id;
  const [general, plums, apples] = [channels[0].id, await channel("plums"), await channel("apples")];
  seed(general, user.id, ARCHIVED, (i) => `seed ${String(i).padStart(5, "0")}: what a **lovely** day for the _garden_, see https://example.com/${i} and \`code\``);
  seed(plums, user.id, 180, (i) => (i === 20 ? "Les **prunes** sont mûres" : i === 90 ? "more prunes to pick" : `line ${i}`));
  seed(apples, user.id, 30, (i) => `apple ${i}`);
  await writeFile(ARCHIVE, JSON.stringify({ id, code, general, plums, apples }));
}

// The run's fresh database has no account: the setup page makes the admin with the setup token from the server's
// logs. Its session, with the authenticator app admin pages need, is kept for the tests' invites (fixtures.ts adminAPI).
test("the first admin sets the instance up with the setup token", async ({ page, context }) => {
  await offline(context);
  await page.goto("/");
  await expect(page.getByRole("heading", { name: "Create the admin account" })).toBeVisible();
  await page.getByLabel("Setup token").fill("not the token");
  await page.getByLabel("Name").fill("Admin");
  await page.getByLabel("Email").fill(ADMIN);
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Create admin account" }).click();
  await expect(page.getByRole("alert")).toBeVisible();

  await page.getByLabel("Setup token").fill(SETUP_TOKEN);
  await page.getByRole("button", { name: "Create admin account" }).click();
  await expect(home(page)).toBeVisible();
  // The admin pages need a second factor first.
  await mainNav(page).getByRole("link", { name: "Admin" }).click();
  await expect(page.getByRole("heading", { name: "Admins need a second factor" })).toBeVisible();
  const { secret } = await (await page.request.post("/api/me/totp", { data: { password: PASSWORD } })).json();
  expect((await page.request.put("/api/me/totp", { data: { code: totp(secret) } })).ok()).toBe(true);
  await page.reload();
  await expect(page.getByRole("heading", { name: "People", level: 1 })).toBeVisible();
  await mainNav(page).getByRole("link", { name: "Messages" }).click();
  await expect(home(page)).toBeVisible();
  await mkdir("e2e-auth", { recursive: true });
  await context.storageState({ path: ADMIN_STATE });
  await writeFile(`${ADMIN_STATE}.secret`, secret);
  await archive(page);
});
