import { readFileSync } from "node:fs";
import type { Page } from "@playwright/test";

import { expect, openActions, orchard, test } from "./fixtures";

const NAME = "Plan du potager, été 2026, version définitive relue par tout le monde.html";

async function pick(page: Page, file: { name: string; mimeType: string; buffer: Buffer }) {
  const chooser = page.waitForEvent("filechooser");
  await page.getByRole("button", { name: "Add a file" }).click();
  await (await chooser).setFiles(file);
}

// Ana picks a file, takes it back, picks it again and sends it with a text. Bo, in French, sees its name and size live
// and downloads it, a page though it is; Ana replies to it, then deletes it.
test("people send files in a channel", async ({ page, account: _, bo, phone }) => {
  const { id, general } = await orchard(page, bo);
  expect((await bo.request.patch("/api/me", { data: { language: "fr" } })).ok(), "French").toBeTruthy();
  for (const p of [page, bo]) await p.goto(`/c/${id}/${general}`);
  await expect(bo.getByRole("textbox", { name: "Écrire dans #general" })).toBeVisible();
  const html = "<script>document.title = 'opened'</script>".repeat(30);
  const file = { name: NAME, mimeType: "text/html", buffer: Buffer.from(html) };
  const composer = page.getByRole("textbox", { name: "Message #general" });
  const send = page.getByRole("button", { name: "Send", exact: true });

  await pick(page, file);
  await expect(page.getByText("File to send:")).toBeAttached();
  await expect(composer).toBeFocused();
  if (phone) expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth), "no sideways scroll").toBe(true);
  await page.getByRole("button", { name: "Remove the file" }).click();
  await expect(send).toBeDisabled();
  await pick(page, file);
  await composer.fill("Have a look");
  await send.click();
  await expect(page.getByText("File to send:")).toBeHidden();

  const link = bo.getByRole("link", { name: `Télécharger ${NAME}, 1 ko` });
  await expect(link).toBeVisible();
  await expect(bo.getByRole("list", { name: "Messages de #general" }).getByText("Have a look")).toBeVisible();
  await expect(bo.getByRole("status").filter({ hasText: `Ana : Fichier ${NAME} : Have a look` })).toBeAttached();
  if (phone) expect(await bo.evaluate(() => document.documentElement.scrollWidth <= innerWidth), "no sideways scroll").toBe(true);
  const coming = bo.waitForEvent("download");
  await link.click();
  const download = await coming;
  expect(download.suggestedFilename().replaceAll("_", " ")).toBe(NAME); // Safari writes its own spaces
  expect(readFileSync(await download.path(), "utf8")).toBe(html);
  // Typed in the address bar, it downloads all the same: it never shows as a page of the app's.
  const href = (await link.getAttribute("href"))!;
  const res = await bo.request.get(href);
  expect(res.headers()["content-disposition"]).toMatch(/^attachment;/);
  expect(res.headers()["content-type"]).toBe("application/octet-stream");

  await openActions(page.getByRole("button", { name: /^Actions on Ana's message/ }));
  await page.getByRole("menuitem", { name: "Reply" }).click();
  await composer.fill("Any thoughts?");
  await send.click();
  await expect(bo.getByRole("button", { name: `En réponse à Ana : Fichier ${NAME} : Have a look`, exact: true })).toBeVisible();

  await openActions(page.getByRole("button", { name: /^Actions on Ana's message/ }).first());
  await page.getByRole("menuitem", { name: "Delete" }).click();
  await page.getByRole("alertdialog").getByRole("button", { name: "Delete" }).click();
  await expect(link).toHaveCount(0);
  expect((await bo.request.get(href)).status()).toBe(404);
});

// A file over the server's limit is told so before it is sent.
test("a file too big isn't sent", async ({ page, account: _, bo }) => {
  const { id, general } = await orchard(page, bo);
  await page.goto(`/c/${id}/${general}`);
  await pick(page, { name: "video.mp4", mimeType: "video/mp4", buffer: Buffer.alloc((25 << 20) + 1) });
  await expect(page.getByText("A file can be 25 MB at most here.")).toBeVisible();
  await expect(page.getByRole("button", { name: "Remove the file" })).toBeHidden();
});
