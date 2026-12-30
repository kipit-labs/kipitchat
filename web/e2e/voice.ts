import type { Page } from "@playwright/test";

import { expect } from "./fixtures";

/** A community of page's with a voice channel, lounge, and other in it; both on lounge. */
export async function lounge(page: Page, other: Page) {
  const c = await (await page.request.post("/api/communities", { data: { name: "Band" } })).json();
  const ch = await (await page.request.post("/api/channels", { data: { community_id: c.id, kind: "voice", name: "lounge" } })).json();
  const { code } = await (await page.request.post(`/api/communities/${c.id}/invites`, { data: {} })).json();
  expect((await other.request.post(`/api/invites/${code}`)).ok(), "join").toBeTruthy();
  for (const p of [page, other]) {
    await p.goto(`/c/${c.id}/${ch.id}`);
    await expect(p.getByRole("heading", { name: "lounge", level: 2 })).toBeVisible();
  }
}

export const controls = (page: Page) => page.getByRole("group", { name: "Call controls" });
export const bar = (page: Page) => page.getByRole("region", { name: "Voice call" });
export const people = (page: Page) => page.getByRole("list", { name: "In the channel" });
/** Someone in the voice channel; their accessible name says whether they talk, are muted or deafened. */
export const person = (page: Page, name: string) => people(page).getByRole("listitem").filter({ hasText: name });
export const said = (page: Page, name: string) => () => person(page, name).getAttribute("aria-label");

/** Leaves the voice channel's page for the text channel beside it, the call in the bar. */
export async function toGeneral(page: Page) {
  await page.getByRole("navigation", { name: "Channels" }).getByRole("link", { name: "general" }).click();
  await expect(page.getByRole("heading", { name: "general", level: 2 })).toBeVisible();
}
