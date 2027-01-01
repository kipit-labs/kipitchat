import type { Page } from "@playwright/test";

import { expect, orchard, say, test } from "./fixtures";

const list = (page: Page) => page.getByRole("list", { name: /^Messages in #/ });
const message = (page: Page, text: string) => list(page).getByRole("listitem").filter({ hasText: text });
/** The composer: a combobox while it suggests. */
const composer = (page: Page) => page.getByLabel(/^Message #/);
const people = (page: Page) => page.getByRole("listbox", { name: "People to mention" });
const options = (page: Page) => people(page).getByRole("option");
/** Checks who is suggested, as it is read out. */
async function suggested(page: Page, names: string[]) {
  await expect(options(page)).toHaveCount(names.length);
  for (const [i, name] of names.entries()) await expect(options(page).nth(i)).toHaveAccessibleName(name);
}
const send = (page: Page) => page.getByRole("button", { name: "Send", exact: true });
const me = async (page: Page): Promise<string> => (await (await page.request.get("/api/auth/state")).json()).user.id;
/** The row of a message, which a mention of you marks. */
const row = (page: Page, text: string) => message(page, text).locator("xpath=./div[last()]");

/** Lets other in page's community. */
async function letIn(page: Page, id: string, other: Page) {
  const { code } = await (await page.request.post(`/api/communities/${id}/invites`, { data: {} })).json();
  expect((await other.request.post(`/api/invites/${code}`)).ok(), "join").toBeTruthy();
}

/** How many unread mentions page's person has. */
const mentions = async (page: Page) => {
  const all: { mentions: number }[] = await (await page.request.get("/api/unreads")).json();
  return all.reduce((n, u) => n + u.mentions, 0);
};

// @ suggests who is there but you; typing narrows it, accents aside; the arrows, Enter and Tab pick, Escape closes.
test("mentioning someone takes only the keyboard", async ({ page, account: _, bo, fromKipitid, phone }) => {
  const zoe = await fromKipitid("Zoé de la Cruz");
  const { id, general } = await orchard(page, bo);
  await letIn(page, id, zoe);
  await page.goto(`/c/${id}/${general}`);
  await composer(page).focus();
  await page.keyboard.type("hi @");
  await suggested(page, ["Bo", "Zoé de la Cruz"]);
  await expect(composer(page)).toHaveRole("combobox");
  await expect(composer(page)).toHaveAttribute("aria-expanded", "true");
  await expect(composer(page)).toHaveAttribute("aria-controls", (await people(page).getAttribute("id"))!);
  await expect(page.getByText("2 people to mention")).toBeAttached(); // read out
  const active = async (name: string) => {
    const option = people(page).getByRole("option", { name, selected: true });
    await expect(composer(page)).toHaveAttribute("aria-activedescendant", (await option.getAttribute("id"))!);
  };
  await active("Bo");
  await page.keyboard.press("ArrowDown");
  await active("Zoé de la Cruz");
  await page.keyboard.press("ArrowDown");
  await active("Bo");
  await page.keyboard.press("ArrowUp");
  await active("Zoé de la Cruz");
  await page.keyboard.press("Enter");
  await expect(composer(page)).toHaveValue("hi @ZoédelaCruz ");
  await expect(people(page)).toBeHidden();
  await expect(composer(page)).toHaveRole("textbox");
  await expect(composer(page)).toBeFocused();

  await page.keyboard.type("and @b");
  await suggested(page, ["Bo"]);
  await page.keyboard.press("Tab");
  await expect(composer(page)).toHaveValue("hi @ZoédelaCruz and @Bo ");
  await expect(composer(page)).toBeFocused();

  // Closed by Escape, it stays so for that name.
  await page.keyboard.type("@z");
  await expect(options(page)).toHaveCount(1);
  await page.keyboard.press("Escape");
  await expect(people(page)).toBeHidden();
  await page.keyboard.type("o");
  await expect(composer(page)).toHaveValue("hi @ZoédelaCruz and @Bo @zo");
  await expect(people(page)).toBeHidden();
  for (let i = 0; i < 4; i++) await page.keyboard.press("Backspace");

  if (phone) await send(page).click();
  else await page.keyboard.press("Enter");
  await expect(message(page, "hi @ZoédelaCruz and @Bo")).toBeVisible();
  expect(await mentions(bo)).toBe(1);
  expect(await mentions(zoe)).toBe(1);
});

// In the middle of a text, by a click or a tap, the keyboard staying up; a name written whole asks for nothing.
test("someone is picked by hand, in the middle of a text", async ({ page, account: _, bo, fromKipitid, phone }) => {
  const zoe = await fromKipitid("Zoé de la Cruz");
  const { id, general } = await orchard(page, bo);
  await letIn(page, id, zoe);
  await page.goto(`/c/${id}/${general}`);
  await composer(page).fill("ask  about it");
  await composer(page).evaluate((el: HTMLTextAreaElement) => el.setSelectionRange(4, 4));
  await page.keyboard.type("@cruz");
  await options(page).filter({ hasText: "Zoé" })[phone ? "tap" : "click"]();
  await expect(composer(page)).toHaveValue("ask @ZoédelaCruz about it");
  await expect(composer(page)).toBeFocused();
  await page.keyboard.type("!"); // where the mention ends
  await expect(composer(page)).toHaveValue(/^ask @ZoédelaCruz ?! ?about it$/);

  await composer(page).fill("");
  await page.keyboard.type("@bo");
  await expect(composer(page)).toHaveValue("@bo");
  await expect(people(page)).toBeHidden();
  if (phone) await send(page).click();
  else await page.keyboard.press("Enter");
  await expect(message(page, "@bo")).toBeVisible();
});

// Escape closes the suggestions, not the reply being written.
test("closing the suggestions keeps the reply", async ({ page, account: _, bo }) => {
  const { id, general } = await orchard(page, bo);
  await say(page, general, "Plums are ripe");
  await page.goto(`/c/${id}/${general}`);
  await expect(message(page, "Plums are ripe")).toBeVisible(); // what ArrowUp edits
  await composer(page).focus();
  await page.keyboard.press("ArrowUp");
  await expect(page.getByText("Editing your message")).toBeVisible();
  await page.keyboard.type(" @b");
  await suggested(page, ["Bo"]);
  await page.keyboard.press("Escape");
  await expect(people(page)).toBeHidden();
  await expect(page.getByText("Editing your message")).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByText("Editing your message")).toBeHidden();
});

test("a private channel suggests only who is in it", async ({ page, account: _, bo, fromKipitid }) => {
  const zoe = await fromKipitid("Zoé de la Cruz");
  const { id } = await orchard(page, bo);
  await letIn(page, id, zoe);
  const den = await (await page.request.post("/api/channels", { data: { community_id: id, kind: "text", name: "den", private: true } })).json();
  expect((await page.request.put(`/api/channels/${den.id}/members/${await me(zoe)}`)).ok(), "let in").toBeTruthy();
  await say(page, den.id, "ask @Bo or @ZoédelaCruz");
  await page.goto(`/c/${id}/${den.id}`);
  await composer(page).focus();
  await page.keyboard.type("@");
  await suggested(page, ["Zoé de la Cruz"]);
  // Nor is Bo, who can't see it, mentioned there.
  await expect(message(page, "ask").getByText("@ZoédelaCruz", { exact: true })).toBeVisible();
  await expect(message(page, "ask").getByText("@Bo", { exact: true })).toHaveCount(0);
});

test("only real mentions stand out, and the messages that mention you", async ({ page, account: _, bo }) => {
  const { id, general } = await orchard(page, bo);
  await say(page, general, "Plums are ripe");
  const [first] = await (await bo.request.get(`/api/channels/${general}/messages`)).json();
  await say(bo, general, "ask @ana or @nobody");
  await say(bo, general, "@everyone from a member");
  await bo.request.post(`/api/channels/${general}/messages`, { data: { nonce: crypto.randomUUID(), body: "which ones?", reply_to: first.id } });
  await say(page, general, "@everyone, @Bo knows");
  for (const p of [page, bo]) await p.goto(`/c/${id}/${general}`);

  const asked = message(page, "ask");
  await expect(asked.getByText("@ana", { exact: true })).toBeVisible();
  await expect(asked).toContainText("@nobody");
  await expect(asked.getByText("@nobody", { exact: true })).toHaveCount(0);

  const marked = (p: Page, text: string) => row(p, text).evaluate((el) => getComputedStyle(el).boxShadow !== "none");
  expect(await marked(page, "ask")).toBe(true);
  expect(await marked(page, "which ones?")).toBe(true); // a reply to her
  expect(await marked(page, "from a member")).toBe(false); // who may not call everyone
  expect(await marked(page, "knows")).toBe(false); // her own
  expect(await marked(bo, "knows")).toBe(true);
  expect(await marked(bo, "ask")).toBe(false);
});
