import { expect, test } from "./fixtures";

// No service worker: it would answer the request page.route changes.
test.use({ serviceWorkers: "block" });

// The theme kipitid's admin has kipitchat take reaches every page, in both themes, signed out too; the tests' provider
// has none to give, so the state says it here.
test("the app wears kipitid's theme", async ({ page }) => {
  const button = page.getByRole("button", { name: "Sign in", exact: true });
  await page.emulateMedia({ colorScheme: "light" });
  await page.goto("/login");
  await expect(button).toHaveCSS("background-color", "rgb(168, 85, 0)"); // its own
  await page.route("**/api/auth/state", async (route) => {
    const res = await route.fetch();
    await route.fulfill({ response: res, json: { ...(await res.json()), theme: { accent: "#4c6a92", accentDark: "#88c0d0", radius: "none" } } });
  });
  await page.reload();
  await expect(button).toHaveCSS("background-color", "rgb(76, 106, 146)");
  await expect(button).toHaveCSS("border-radius", "0px");
  await page.emulateMedia({ colorScheme: "dark" });
  await expect(button).toHaveCSS("background-color", "rgb(136, 192, 208)");
  await expect(button).toHaveCSS("color", "rgb(22, 22, 26)");
  await page.unrouteAll({ behavior: "ignoreErrors" });
});
