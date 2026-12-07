import { type Page } from "@playwright/test";

import { expect, home, test } from "./fixtures";

const openFriends = async (page: Page) => {
  await page.getByRole("link", { name: /^Friends/ }).click();
  await expect(page.getByRole("heading", { name: "Friends", level: 1 })).toBeVisible();
};
/** The link the friends page gives to share. */
const myLink = async (page: Page) => (await page.getByText(/^http:\/\/localhost:\d+\/friends\/\w{26}$/).textContent()) ?? "";
const friends = (page: Page) => page.getByRole("list", { name: /^\d+ friends?$/ });

test("two people become friends through a link, live on both sides, and part", async ({ fromKipitid }) => {
  const ana = await fromKipitid("Ana");
  const bo = await fromKipitid("Bo");
  await openFriends(ana);
  const link = await myLink(ana);

  // Bo opens it, and asks.
  await bo.goto(link);
  await bo.getByRole("button", { name: "Add friend" }).click();
  await expect(bo.getByRole("list", { name: "Sent requests" }).getByRole("link", { name: /Ana/ })).toBeVisible();

  // Ana, elsewhere in the app, sees a request came, and accepts.
  await ana.goto("/");
  await expect(home(ana)).toBeVisible();
  await ana.getByRole("link", { name: "Friends, 1 request" }).click();
  await ana.getByRole("list", { name: "Friend requests" }).getByRole("button", { name: "Accept" }).click();
  await expect(friends(ana).getByRole("link", { name: /Bo/ })).toBeVisible();
  await expect(friends(bo).getByRole("link", { name: /Ana/ })).toBeVisible();

  await friends(bo).getByRole("button", { name: "Unfriend" }).click();
  await bo.getByRole("alertdialog").getByRole("button", { name: "Unfriend" }).click();
  await expect(bo.getByText("No friends yet.")).toBeVisible();
  await expect(ana.getByText("No friends yet.")).toBeVisible();
});

test("a friend link pasted wrong, yours, or of nobody says so", async ({ fromKipitid }) => {
  const ana = await fromKipitid("Ana");
  await openFriends(ana);
  const link = await myLink(ana);
  const field = ana.getByLabel("Their link");
  await field.fill("hello");
  await expect(ana.getByText("This isn't a friend link.")).toBeVisible();
  await field.fill(link);
  await expect(ana.getByText("This is your own link: send it to a friend.")).toBeVisible();
  await field.fill("01JDZ0000000000000000000ZZ");
  await expect(ana.getByText("Nobody has this link.")).toBeVisible();
});

test("an account without kipitid is told why it can't have friends", async ({ page, account, fromKipitid }) => {
  const bo = await fromKipitid("Bo");
  await openFriends(bo);
  const link = await myLink(bo);
  expect(account.name).toBe("Ana");
  await page.goto(link);
  await page.getByRole("button", { name: "Add friend" }).click();
  await expect(page.getByText("Friends are kept by kipitid, and one of you hasn't signed in with it yet.")).toBeVisible();
});
