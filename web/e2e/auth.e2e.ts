import { expect, home, inviteLink, mainNav, openSettings, PASSWORD, test } from "./fixtures";

test("a member joins through an invite, signs out and back in", async ({ page, account }) => {
  await openSettings(page);
  await expect(page.getByRole("group", { name: "Name" })).toContainText(account.name);
  await page.getByRole("button", { name: "Sign out", exact: true }).click();

  await expect(page.getByRole("heading", { name: "Sign in", exact: true })).toBeVisible();
  await page.getByLabel("Email").fill(account.email);
  await page.getByLabel("Password").fill("not the password");
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(page.getByRole("alert")).toHaveText("Wrong email or password.");

  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  // Back where the member signed out.
  await expect(page.getByRole("heading", { name: "Account", level: 1 })).toBeVisible();
  await expect(page.getByText("the communities you own pass to their oldest admin or member")).toBeVisible();
  expect((await page.request.get("/api/me")).ok()).toBe(true);
});

test("an invite link works once", async ({ page, baseURL }) => {
  const link = await inviteLink(baseURL, `e2e-${crypto.randomUUID()}@e2e.test`);
  await page.goto(link);
  await page.getByLabel("Name").fill("Bo");
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Create account" }).click();
  await expect(home(page)).toBeVisible();

  await page.context().clearCookies();
  await page.goto(link);
  await expect(page.getByRole("heading", { name: "This invite doesn't work" })).toBeVisible();
  await expect(home(page)).toHaveCount(0);
});

// A member has no admin pages: not on the rail, and the address leads back to the account page.
test("the admin pages are the admin's", async ({ page, account: _, admin }) => {
  await expect(mainNav(page).getByRole("link", { name: "Admin" })).toHaveCount(0);
  await page.goto("/admin");
  await expect(page.getByRole("heading", { name: "Account", level: 1 })).toBeVisible();

  await admin.goto("/");
  await mainNav(admin).getByRole("link", { name: "Admin" }).click();
  await expect(admin.getByRole("heading", { name: "People", level: 1 })).toBeVisible();
});

// Its words are longer than in English.
test("the sign-in page's buttons hold their words on the smallest phone, in French", async ({ page }) => {
  await page.setViewportSize({ width: 320, height: 640 });
  await page.goto("/");
  await page.getByRole("link", { name: "Français" }).click();
  await page.goto("/login");
  for (const button of [page.getByRole("button", { name: /clé d'accès$/ }), page.getByRole("link", { name: /^Continuer avec localhost:\d+$/ })]) {
    await expect(button).toBeVisible();
    const room = await button.evaluate((el) => {
      // The icon first; the words, in a box of their own when an ellipsis may end them, last.
      const [box, first, last] = [el, el.firstElementChild!, el.lastElementChild!].map((e) => e.getBoundingClientRect());
      return Math.min(first!.left - box!.left, box!.right - last!.right);
    });
    expect.soft(room, "between the words and the edge").toBeGreaterThanOrEqual(8);
  }
});
