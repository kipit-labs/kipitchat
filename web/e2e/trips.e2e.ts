import type { Page } from "@playwright/test";

import { add, expect, orchard, say, test } from "./fixtures";

// No service worker: it would answer the requests page.route changes.
test.use({ serviceWorkers: "block" });
test.afterEach(async ({ page }) => page.unrouteAll({ behavior: "ignoreErrors" }));

const url = "https://trips.example";
const name = { id: "t1", name: "Belledonne weekend", starts: "2099-06-12", ends: "2099-06-14" };
const hike = { id: "e1", name: "Lac du Merle", date: "2099-06-13", distance_m: 14_200, gain_m: 1050 };
const person = (name: string) => ({ id: "", name, picture: "", avatar_id: `sub-${name}` });
const whole = { ...name, members: ["Alex", "Inès", "Léa", "Tom"].map(person), next: { title: "Train to Grenoble", date: "2099-06-12", starts: "07:42" }, hikes: [hike], polls: [{ id: "p1", question: "Which weekend?" }] };
// A loop, as kipitogether thins it.
const outline = [Array.from({ length: 60 }, (_, i) => [5.98 + 0.02 * Math.sin(i / 9.5) * (1 + 0.3 * Math.sin(i / 2)), 45.2 + 0.012 * Math.cos(i / 9.5)])];

/** kipitogether as page's person has it: its trip, or none of it. */
async function together(page: Page, mine: boolean) {
  const no = { status: 404, json: { error: "not found", code: "not_found" } };
  await page.route("**/api/trips", (r) => r.fulfill({ json: { url, trips: mine ? [name] : [] } }));
  await page.route("**/api/trips/t1", (r) => r.fulfill(mine ? { json: whole } : no));
  await page.route("**/api/trips/t1/hikes/e1", (r) => r.fulfill(mine ? { json: { ...hike, trip: name, outline } } : no));
}

/** A poll of the trip, kept as kipitogether would: page's person answers it, and can only see it without write. */
async function asked(page: Page, write = true) {
  const option = (id: string, day: number, yes: number, maybe: number) => ({ id, starts: `2099-06-${day}`, ends: `2099-06-${day + 2}`, yes, maybe, no: 0, mine: "" });
  const poll = { id: "p1", question: "Which weekend?", trip: name, dates: true, options: [option("o1", 12, 3, 0), option("o2", 19, 1, 2)], closed: false, chosen: "", waiting: ["Tom"], can_answer: write };
  await page.route("**/api/trips/t1/polls/p1", (r) => r.fulfill({ json: poll }));
  await page.route("**/api/trips/t1/polls/p1/answers", (r) => {
    if (poll.closed) return r.fulfill({ status: 409, json: { error: "closed", code: "poll_closed" } });
    for (const [id, answer] of Object.entries<"yes" | "maybe" | "no">(r.request().postDataJSON())) {
      const o = poll.options.find((o) => o.id === id)!;
      if (o.mine) o[o.mine as "yes"]--;
      o[answer]++;
      o.mine = answer;
    }
    return r.fulfill({ status: 204 });
  });
  return poll;
}

// Ana shows a trip, then a hike of it, from the + menu; she sees their cards, and Bo, who isn't in it, that it is
// private and nothing more.
test("a trip and a hike show as cards, to those in the trip", async ({ page, account: _, bo }) => {
  const { id, general } = await orchard(page, bo);
  await together(page, true);
  await together(bo, false);
  for (const p of [page, bo]) await p.goto(`/c/${id}/${general}`);
  await say(page, general, `The plan is up: ${url}/trips/t1`);
  const card = page.getByRole("group", { name: "Trip: Belledonne weekend" });
  await expect(card).toContainText("Friday, June 12 – Sunday, June 14, 2099");
  await expect(card).toContainText("4 people");
  await expect(card).toContainText("Next: Fri, Jun 12, 7:42 AMTrain to Grenoble");
  await expect(card.getByRole("link", { name: "Open Belledonne weekend in kipitogether" })).toHaveAttribute("href", `${url}/trips/t1`);
  await expect(page.getByText("The plan is up:")).toBeVisible();

  const composer = page.getByRole("textbox", { name: "Message #general" });
  await composer.fill("kept");
  await add(page, "Show a trip");
  const picker = page.getByRole("dialog", { name: "Show a trip" });
  await expect(picker.getByRole("button", { name: /Belledonne weekend/ })).toBeFocused();
  await picker.getByRole("button", { name: /Belledonne weekend/ }).click();
  await expect(picker.getByRole("button", { name: /The whole trip/ })).toBeFocused();
  await picker.getByRole("button", { name: /Lac du Merle/ }).click();
  await expect(picker).toBeHidden();
  const route = page.getByRole("group", { name: "Hike: Lac du Merle" });
  await expect(route).toContainText("14.2 km, 1,050 m up");
  await expect(route).toContainText("Saturday, June 13, 2099, Belledonne weekend");
  await expect(route.getByRole("img", { name: "Route of Lac du Merle" })).toBeVisible();
  await expect(route.getByRole("link")).toHaveAttribute("href", `${url}/trips/t1/plan?hike=e1`);
  await expect(route).toBeInViewport({ ratio: 1 }); // the list stays at its end as it grows
  await expect(composer).toHaveValue("kept");
  await expect(composer).toBeFocused();

  const hidden = bo.getByRole("group", { name: "A trip in kipitogether" });
  await expect(hidden).toHaveCount(2);
  await expect(hidden.first()).toContainText("A private trip");
  await expect(bo.getByText("Belledonne")).toHaveCount(0);
  await expect(bo.getByText("Merle")).toHaveCount(0);
});

test("kipitogether away is said, and without one a link is a link", async ({ page, account: _, bo }) => {
  const { id, general } = await orchard(page, bo);
  const away = { status: 409, json: { error: "over", code: "kipitid_session_over" } };
  await page.route("**/api/trips", (r) => r.fulfill(away));
  await page.goto(`/c/${id}/${general}`);
  await bo.goto(`/c/${id}/${general}`); // its server has none
  await say(page, general, `${url}/trips/t1`);
  for (const p of [page, bo]) await expect(p.getByRole("link", { name: `${url}/trips/t1` })).toBeVisible();
  await add(page, "Show a trip");
  await expect(page.getByRole("dialog", { name: "Show a trip" })).toContainText("Sign in with kipitid again to see your trips here.");
  await page.keyboard.press("Escape");
  await expect(page.getByRole("button", { name: "Add", exact: true })).toBeFocused();
  await bo.getByRole("button", { name: "Add", exact: true }).click();
  await expect(bo.getByRole("menuitem", { name: "Add a picture" })).toBeVisible();
  await expect(bo.getByRole("menuitem", { name: "Show a trip" })).toHaveCount(0);
});

test("a poll is answered in the chat", async ({ page, account: _, bo }) => {
  const { id, general } = await orchard(page, bo);
  await together(page, true);
  await together(bo, true);
  const poll = await asked(page);
  await asked(bo, false);
  for (const p of [page, bo]) await p.goto(`/c/${id}/${general}`);
  await add(page, "Show a trip");
  const picker = page.getByRole("dialog", { name: "Show a trip" });
  await picker.getByRole("button", { name: /Belledonne weekend/ }).click();
  await picker.getByRole("button", { name: /Which weekend\?/ }).click();
  const card = page.getByRole("group", { name: "Poll: Which weekend?" });
  await expect(card).toContainText("Waiting for your answer.");
  await expect(card).toBeInViewport({ ratio: 1 });
  await expect(card.getByRole("link")).toHaveAttribute("href", `${url}/trips/t1/polls/p1`);

  const [first, second] = [card.getByRole("listitem").nth(0), card.getByRole("listitem").nth(1)];
  await expect(first).toContainText("3 yes");
  await first.getByRole("radio", { name: "Yes" }).click();
  await second.getByRole("radio", { name: "Maybe" }).click();
  await expect(first).toContainText("4 yes");
  await expect(second).toContainText("1 yes, 3 maybe");
  await expect(card).toContainText("Waiting for Tom.");
  await second.getByRole("radio", { name: "No" }).click(); // another mind
  await expect(second).toContainText("1 yes, 2 maybe, 1 no");

  // Closed over there meanwhile: the answer doesn't hold, and the card says why.
  Object.assign(poll, { closed: true, chosen: "o1" });
  await first.getByRole("radio", { name: "No" }).click();
  await expect(page.getByText("Your answer wasn't saved")).toBeVisible();
  await expect(first).toContainText("Chosen");
  await expect(first).toContainText("Your answer: Yes");
  await expect(card).toContainText("This poll is closed.");
  await expect(card.getByRole("radio")).toHaveCount(0);

  // Bo's server may only see the trips.
  const seen = bo.getByRole("group", { name: "Poll: Which weekend?" });
  await expect(seen).toContainText("Open it to answer.");
  await expect(seen.getByRole("radio")).toHaveCount(0);
});
