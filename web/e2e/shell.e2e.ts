import { expect, home, mainNav, test } from "./fixtures";

// From 1024px the community rail, the conversations and the open one sit side by side. On phones one column at a time:
// the rail and the conversations, then any other page full screen with its way back.
test("the shell shows the columns the screen has room for", async ({ page, account: _, phone }) => {
  const conversation = page.getByRole("heading", { name: "No conversation open", level: 2 });
  await expect(home(page)).toBeVisible();
  await expect(mainNav(page)).toBeVisible();
  await expect(page.getByText("No one to write to yet")).toBeVisible();
  await expect(conversation).toBeVisible({ visible: !phone });

  await expect(page).toHaveTitle("kipitchat");
  await mainNav(page).getByRole("link", { name: "Settings" }).click();
  // The page swapped in takes the focus to its heading, and names the tab.
  await expect(page.getByRole("heading", { name: "Account", level: 1 })).toBeFocused();
  await expect(page).toHaveTitle("Settings · kipitchat");
  const back = page.getByRole("link", { name: "Back" });
  if (phone) {
    await expect(mainNav(page)).toBeHidden();
    await back.click();
    await expect(home(page)).toBeFocused();
    await expect(page).toHaveTitle("kipitchat");
  } else {
    // The rail stays, and leads home.
    await expect(back).toBeHidden();
    await expect(mainNav(page).getByRole("link", { name: "Settings" })).toHaveAttribute("aria-current", "page");
    await mainNav(page).getByRole("link", { name: "Messages" }).click();
    await expect(home(page)).toBeFocused();
    await expect(page).toHaveTitle("kipitchat");
  }
});

// Nothing pushes a page wider than the screen: no sideways scrolling.
test("pages fit the screen", async ({ page, account: _ }) => {
  for (const path of ["/", "/settings"]) {
    await page.goto(path);
    await expect(page.getByRole("heading", { level: 1 })).toBeVisible();
    const [scroll, inner] = await page.evaluate(() => [document.documentElement.scrollWidth, innerWidth]);
    expect(scroll, `${path} is ${scroll}px wide on a ${inner}px screen`).toBeLessThanOrEqual(inner);
  }
});

// The UI speaks the account's language: French, picked on the account page, follows it.
test("the app speaks French", async ({ page, account: _ }) => {
  await page.goto("/settings");
  await page.getByRole("group", { name: "Language" }).getByRole("radio", { name: "Français" }).click();
  await expect(page.getByRole("heading", { name: "Compte", level: 1 })).toBeVisible();
  await page.goto("/");
  await expect(page.getByText("Personne à qui écrire pour l'instant")).toBeVisible();
  await page.getByRole("link", { name: "Réglages" }).click();
  await expect(page.getByRole("heading", { name: "Compte", level: 1 })).toBeFocused();
  await expect(page).toHaveTitle("Réglages · kipitchat");
});

test("the rail shows the version", async ({ page, account: _ }) => {
  await expect(home(page)).toBeVisible();
  await page.goto("/");
  await expect(mainNav(page).getByText(/^v\d+\.\d+\.\d+$/)).toBeVisible();
});
