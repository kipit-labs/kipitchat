import type { Page } from "@playwright/test";

import { expect, openActions, orchard, say, test } from "./fixtures";

const composer = (page: Page) => page.getByRole("textbox", { name: "Message #general" });
const list = (page: Page) => page.getByRole("list", { name: "Messages in #general" });
const send = (page: Page) => page.getByRole("button", { name: "Send", exact: true });
const lines = (n: number) => Array.from({ length: n }, (_, i) => `line ${i}`).join("\n");

/** Ana's #general, with Bo in it, open on page. */
async function open(page: Page, bo: Page) {
  const { id, general } = await orchard(page, bo);
  await page.goto(`/c/${id}/${general}`);
  await expect(composer(page)).toBeVisible();
  return { id, general };
}

// A phone's keyboard goes with the focus: the send button leaves it where it is.
test("the send button keeps the focus in the composer", async ({ page, account: _, bo }) => {
  await open(page, bo);
  for (const text of ["one", "two"]) {
    await composer(page).fill(text);
    await send(page).click();
    await expect(list(page).getByText(text)).toBeVisible();
    await expect(composer(page)).toBeFocused();
  }
});

// Who picks a channel on a desktop writes at once; on a phone it would open the keyboard, and the heading has the focus.
test("a channel picked on a desktop is ready to write in", async ({ page, account: _, bo, phone }) => {
  const { id } = await orchard(page, bo);
  expect((await page.request.post("/api/channels", { data: { community_id: id, kind: "text", name: "plums" } })).ok()).toBeTruthy();
  await page.goto(`/c/${id}`);
  await page.getByRole("link", { name: "plums", exact: true }).click();
  await expect(phone ? page.getByRole("heading", { name: "plums", level: 2 }) : page.getByRole("textbox", { name: "Message #plums" })).toBeFocused();
});

test("the last message stays in view as the composer grows", async ({ page, account: _, bo }) => {
  const { general } = await open(page, bo);
  await say(page, general, lines(60));
  await say(page, general, "the last word");
  const last = list(page).getByText("the last word");
  await expect(last).toBeInViewport({ ratio: 1 });
  await composer(page).fill(lines(6));
  await expect(last).toBeInViewport({ ratio: 1 });
  const [box, field] = [(await last.boundingBox())!, (await composer(page).boundingBox())!];
  expect(box.y + box.height).toBeLessThanOrEqual(field.y);
});

test("the composer's field and buttons line up", async ({ page, account: _, bo }) => {
  await open(page, bo);
  const { y, height } = (await composer(page).boundingBox())!;
  for (const name of ["Add a picture", "Add a file", "Send a GIF", "Send"]) {
    const box = (await page.getByRole("button", { name, exact: true }).boundingBox())!;
    expect([name, box.y, box.height]).toEqual([name, y, height]);
  }
});

// Above the composer: the start of the message replied to or edited; nothing of someone blocked, as in the quote.
test("replying and editing show which message", async ({ page, account: _, bo }) => {
  const { id, general } = await open(page, bo);
  await say(page, general, "Tomatoes are **ripe**");
  await say(bo, general, "I have a basket");
  const act = async (whose: string, what: string) => {
    await openActions(page.getByRole("button", { name: `Actions on ${whose}'s message` }));
    await page.getByRole("menuitem", { name: what }).click();
  };
  await act("Bo", "Reply");
  await expect(page.getByText("Replying to Bo I have a basket")).toBeVisible();
  await act("Ana", "Edit");
  await expect(page.getByText("Editing your message Tomatoes are ripe")).toBeVisible();
  await page.getByRole("button", { name: "Stop editing" }).click();

  const { user } = await (await bo.request.get("/api/auth/state")).json();
  expect((await page.request.put(`/api/social/blocks/${user.id}`)).ok(), "block").toBeTruthy();
  await page.goto(`/c/${id}/${general}`);
  await page.getByRole("button", { name: "Message from someone you blocked" }).click();
  await act("Bo", "Reply");
  const bar = page.getByText("Replying to someone you blocked");
  await expect(bar).toBeVisible();
  await expect(bar).not.toContainText(/Bo|basket/);
});

test.describe("without a service worker", () => {
  // WebKit gives a request to the page's routes only then.
  test.use({ serviceWorkers: "block" });

  test("a message that failed doesn't cover the send button", async ({ page, account: _, bo }) => {
    await open(page, bo);
    await composer(page).fill("x".repeat(10));
    await page.route(
      (url) => url.pathname.endsWith("/messages"),
      (route) => (route.request().method() === "POST" ? route.fulfill({ status: 502, body: "" }) : route.fallback()),
    );
    await send(page).click();
    const toast = page.getByRole("listitem").filter({ hasText: "Couldn't send the message" });
    await expect(toast).toBeVisible();
    await expect(composer(page)).toHaveValue("x".repeat(10));
    await send(page).click({ trial: true });
  });
});

test("a message written offline says it goes once back, and goes", async ({ page, context, account: _, bo }) => {
  await open(page, bo);
  await bo.goto(page.url());
  await context.setOffline(true);
  await composer(page).fill("from the train");
  await send(page).click();
  const waits = page.getByText("Your message goes once you're back online.");
  await expect(waits).toBeVisible();
  await context.setOffline(false);
  await expect(list(bo).getByText("from the train")).toBeVisible();
  await expect(waits).toBeHidden();
});
