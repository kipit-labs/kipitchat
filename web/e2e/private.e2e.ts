import { expect, orchard, say, test } from "./fixtures";

// Ana makes a private channel and writes in it. Bo, in French, on another channel of the community, sees nothing of it;
// added, Bo finds it at once and reads it; taken out while reading, Bo loses it at once.
test("a private channel shows to those added to it alone", async ({ page, account: _, bo, phone }) => {
  const { id, general } = await orchard(page, bo);
  expect((await bo.request.patch("/api/me", { data: { language: "fr" } })).ok(), "French").toBeTruthy();
  await page.goto(`/c/${id}/settings?tab=channels`);
  await page.getByRole("button", { name: "Add a text channel" }).click();
  const add = page.getByRole("dialog", { name: "Add a text channel" });
  await add.getByLabel("Channel name").fill("den");
  await add.getByRole("checkbox", { name: "Private channel" }).click();
  await add.getByRole("button", { name: "Add" }).click();
  await expect(add).toBeHidden();
  const row = page.getByRole("list", { name: "Text channels" }).getByRole("listitem").filter({ hasText: "den" });
  await expect(row.getByRole("img", { name: "Private" })).toBeVisible();
  const { channels } = await (await page.request.get(`/api/communities/${id}`)).json();
  const den = channels.find((c: { name: string }) => c.name === "den").id;
  await say(page, den, "the plan");

  // Kept out: its address leads nowhere, and the list goes without it.
  await bo.goto(`/c/${id}/${den}`);
  await expect(bo.getByRole("heading", { name: "Salon introuvable", level: 2 })).toBeAttached();
  await bo.goto(`/c/${id}`);
  const list = bo.getByRole("navigation", { name: "Salons" });
  await expect(list.getByRole("link", { name: "general" })).toBeVisible();
  await expect(list.getByRole("link", { name: "den" })).toHaveCount(0);

  await row.getByRole("button", { name: "Actions for den" }).click();
  await page.getByRole("menuitem", { name: "Who is in it" }).click();
  const people = page.getByRole("dialog", { name: "Who is in den" });
  await people.getByRole("checkbox", { name: "Bo" }).click();
  await expect(people.getByRole("checkbox", { name: "Bo" })).toBeChecked();
  await list.getByRole("link", { name: "den" }).click();
  await expect(bo.getByRole("heading", { name: "den", level: 2 })).toBeVisible();
  await expect(bo.getByRole("img", { name: "Privé" }).last()).toBeVisible();
  await expect(bo.getByText("the plan")).toBeVisible();
  // Its members are those in it.
  if (phone) await bo.getByRole("button", { name: "Membres" }).click();
  const members = bo.getByRole("list", { name: "Membres" });
  await expect(members.getByRole("listitem")).toHaveCount(2);
  if (phone) await bo.keyboard.press("Escape");

  await people.getByRole("checkbox", { name: "Bo" }).click();
  await expect(people.getByRole("checkbox", { name: "Bo" })).not.toBeChecked();
  await expect(bo.getByText("the plan")).toHaveCount(0);
  await expect(bo.getByRole("link", { name: "den", includeHidden: true })).toHaveCount(0);

  // Added again, Bo reads what was said meanwhile.
  await bo.goto(`/c/${id}/${general}`);
  await say(page, den, "plan B");
  await people.getByRole("checkbox", { name: "Bo" }).click();
  if (phone) await bo.goto(`/c/${id}`);
  await list.getByRole("link", { name: /^den/ }).click();
  await expect(bo.getByText("plan B")).toBeVisible();

  // Made an admin, Bo stays listed, and the owner is told they would stay in without the role.
  const { id: boId } = await (await bo.request.get("/api/me")).json();
  expect((await page.request.patch(`/api/communities/${id}/members/${boId}`, { data: { role: "admin" } })).ok(), "admin").toBeTruthy();
  await page.reload();
  await row.getByRole("button", { name: "Actions for den" }).click();
  await page.getByRole("menuitem", { name: "Who is in it" }).click();
  const admin = people.getByRole("checkbox", { name: "Bo" });
  await expect(admin).toBeChecked();
  await expect(people.getByText("Admin, and added here: stays in when no longer an admin.")).toBeVisible();
  await admin.click();
  await expect(admin).toHaveCount(0);
});
