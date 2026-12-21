// The home page: what / is to the signed out, served as it is (no app in it). Registration is closed in these runs.
import { expect, home, homepage, PASSWORD, test } from "./fixtures";

test("the signed out get the home page, and the app once signed in", async ({ page, account }) => {
  await expect(home(page)).toBeVisible();
  await page.context().clearCookies();
  const refused: string[] = [];
  page.on("console", (m) => m.type() === "error" && refused.push(m.text()));
  await page.goto("/");
  await expect(homepage(page)).toBeVisible();
  // An account is by invite here, so none is offered.
  await expect(page.getByRole("link", { name: "Create an account" })).toHaveCount(0);
  const [scroll, inner] = await page.evaluate(() => [document.documentElement.scrollWidth, innerWidth]);
  expect(scroll).toBeLessThanOrEqual(inner);
  expect(refused, "what the security headers refuse").toEqual([]);

  await page.getByRole("navigation").getByRole("link", { name: "Sign in" }).click();
  await page.getByLabel("Email").fill(account.email);
  await page.getByLabel("Password").fill(PASSWORD);
  await page.getByRole("button", { name: "Sign in", exact: true }).click();
  await expect(home(page)).toBeVisible();
  await expect(page).toHaveURL(/:\d+\/$/);
  await page.reload();
  await expect(home(page)).toBeVisible();
  // Back to where the home page was: signed in, it is the app.
  await page.goBack();
  await expect(home(page)).toBeVisible();
});

test("the home page's language is the app's too", async ({ page }) => {
  await page.goto("/");
  await page.getByRole("link", { name: "Français" }).click();
  await expect(page.getByRole("heading", { name: "Écrivez-le, ou venez le dire.", level: 1 })).toBeVisible();
  await page.getByRole("navigation").getByRole("link", { name: "Se connecter" }).click();
  await expect(page.getByRole("heading", { name: "Connexion", exact: true })).toBeVisible();
});
