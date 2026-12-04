import { expect, home, mainNav, test } from "./fixtures";

// From 1024px the community rail, the channels, the channel and its members sit side by side, the members toggled. On
// phones one column at a time: the rail and the channels, then any other page full screen with its way back.
test("the shell shows the columns the screen has room for", async ({ page, account: _, phone }) => {
  const channel = page.getByRole("heading", { name: "No channel open", level: 2 });
  const members = page.getByRole("heading", { name: "Members", level: 2 });
  await expect(home(page)).toBeVisible();
  await expect(mainNav(page)).toBeVisible();
  await expect(page.getByText("No community yet")).toBeVisible();
  if (phone) {
    await expect(channel).toBeHidden();
    await expect(members).toBeHidden();
  } else {
    await expect(channel).toBeVisible();
    await expect(members).toBeVisible();
    const toggle = page.getByRole("button", { name: "Members" });
    await expect(toggle).toHaveAttribute("aria-expanded", "true");
    await expect(toggle).toHaveAttribute("aria-controls", "members");
    await toggle.click();
    await expect(members).toBeHidden();
    await expect(toggle).toHaveAttribute("aria-expanded", "false");
    await toggle.click();
    await expect(members).toBeVisible();
  }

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
    await mainNav(page).getByRole("link", { name: "Home" }).click();
    await expect(home(page)).toBeVisible();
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
  await expect(page.getByRole("heading", { name: "Communautés", level: 1 })).toBeVisible();
});
