// Signing in at the provider (e2e/oidc.mjs, a fake kipitid), next to passwords.
import { expect, home, homepage, mainNav, openSettings, PASSWORD, provider, signInAtProvider, test } from "./fixtures";

test("a member signs in with kipitid, is admin by its groups, and signing out signs out of kipitid", async ({ page }) => {
  const email = `e2e-${crypto.randomUUID()}@e2e.test`;
  await page.goto("/login");
  await signInAtProvider(page, email, { name: "Ana", admin: true });

  await expect(home(page)).toBeVisible();
  // kipitid's admins sign in there with a second factor: the admin pages open at once.
  await mainNav(page).getByRole("link", { name: "Admin" }).click();
  await expect(page.getByRole("heading", { name: "People", level: 1 })).toBeVisible();
  // Their second factor is at kipitid: they aren't shown as an admin without one (the list says nothing of it, their details do).
  const entry = page.getByRole("listitem").filter({ hasText: email });
  await expect(page.getByRole("region", { name: "Admins" }).filter({ hasText: email })).toBeVisible();
  await expect(entry).not.toContainText("No 2FA");
  await entry.getByRole("button", { name: "Ana", exact: true }).click();
  await expect(page.getByRole("dialog", { name: "Ana" }).getByText(/At localhost:\d+/).first()).toBeVisible();

  await page.goto("/settings");
  // Its name is kipitid's: read, not edited here.
  await expect(page.getByRole("group", { name: "Name" })).toContainText("Ana");
  await expect(page.getByRole("textbox", { name: "Name" })).toHaveCount(0);
  await expect(page.getByText(/^You sign in with localhost:\d+: your password, passkeys and authenticator app are there\.$/)).toBeVisible();
  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  // kipitid signs out too, then sends the browser to /: the home page, now.
  await expect(homepage(page)).toBeVisible();
  await page.getByRole("navigation").getByRole("link", { name: "Sign in" }).click();
  // Signed out of kipitid too: it asks who signs in again.
  await signInAtProvider(page, email);
  // The same account, no longer admin: kipitid's groups decide at each sign-in.
  await expect(home(page)).toBeVisible();
  await expect(mainNav(page).getByRole("link", { name: "Admin" })).toHaveCount(0);
  await openSettings(page);
  await expect(page.getByRole("group", { name: "Name" })).toContainText("Ana");
});

test("an account made before kipitid links to it with its password, once", async ({ page, account }) => {
  await openSettings(page);
  await page.getByRole("button", { name: "Sign out", exact: true }).click();
  await signInAtProvider(page, account.email);
  await expect(page.getByRole("heading", { name: "Link your existing account" })).toBeVisible();
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Link account" }).click();
  await expect(home(page)).toBeVisible();
  expect((await page.request.post("/api/auth/login", { data: { email: account.email, password: PASSWORD } })).ok()).toBe(false);
});

// A failed sign-in at the provider lands on the sign-in page with its code, which the page says in words.
test("a failed sign-in at kipitid says what went wrong", async ({ page }) => {
  await page.goto("/?external_error=oidc_expired");
  await expect(page.getByRole("heading", { name: "Sign in", exact: true })).toBeVisible();
  await expect(page.getByRole("alert")).toHaveText("This sign-in expired or was started in another browser: start again.");
});

test.describe("with kipitid the only way in", () => {
  // No service worker: it would answer the requests page.route changes.
  test.use({ serviceWorkers: "block" });

  test("goes straight there and back to the page, but not right after signing out", async ({ page }) => {
    await page.route("**/api/auth/state", async (route) => {
      const res = await route.fetch();
      await route.fulfill({ response: res, json: { ...(await res.json()), localOff: true, passkeys: false } });
    });
    await page.goto("/settings");
    await expect(page.getByRole("heading", { name: "Sign in to fake kipitid" })).toBeVisible();
    await page.getByLabel("Email").fill(`e2e-${crypto.randomUUID()}@e2e.test`);
    await page.getByLabel("Name").fill("Ana");
    await page.getByRole("button", { name: "Sign in" }).click();
    await expect(page.getByRole("group", { name: "Name" })).toContainText("Ana");
    await expect(page).toHaveURL(/\/settings$/);

    await page.getByRole("button", { name: "Sign out", exact: true }).click();
    await expect(homepage(page)).toBeVisible();
    await page.getByRole("navigation").getByRole("link", { name: "Sign in" }).click();
    await expect(page.getByRole("link", { name: provider })).toBeVisible();
  });

  test("the home page's sign-in goes straight there, and back to the app", async ({ page }) => {
    await page.route("**/api/auth/state", async (route) => {
      const res = await route.fetch();
      await route.fulfill({ response: res, json: { ...(await res.json()), localOff: true, passkeys: false } });
    });
    await page.goto("/");
    await page.getByRole("navigation").getByRole("link", { name: "Sign in" }).click();
    await expect(page.getByRole("heading", { name: "Sign in to fake kipitid" })).toBeVisible();
    await page.getByLabel("Email").fill(`e2e-${crypto.randomUUID()}@e2e.test`);
    await page.getByLabel("Name").fill("Ana");
    await page.getByRole("button", { name: "Sign in" }).click();
    await expect(home(page)).toBeVisible();
    await expect(page).toHaveURL(/:\d+\/$/);
  });
});
