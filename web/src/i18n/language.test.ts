// Loaded before the browser is faked: they look for a real one.
import "@kipit-labs/accounts";
import "@kipit-labs/social";
import { afterEach, expect, it, vi } from "vitest";

/** The language the app starts in, on a browser with these. */
async function start(cookie: string, saved: string | null, languages: string[]) {
  vi.resetModules();
  vi.stubGlobal("document", { cookie, documentElement: { lang: "" } });
  vi.stubGlobal("localStorage", { getItem: () => saved, setItem: () => {} });
  vi.stubGlobal("navigator", { languages });
  const { default: i18n, setLanguage } = await import("./index");
  return { i18n, setLanguage };
}

afterEach(() => void vi.unstubAllGlobals());

it("starts in the cookie's language, then the one saved before it, then the browser's", async () => {
  expect((await start("a=b; lang=fr", "en", ["en"])).i18n.language).toBe("fr");
  expect((await start("lang=xx; slang=en", "fr", ["en"])).i18n.language).toBe("fr");
  expect((await start("", null, ["de", "fr-CA"])).i18n.language).toBe("fr");
  expect((await start("", null, ["de"])).i18n.language).toBe("en");
});

it("tells the server the language picked, by the cookie", async () => {
  const { setLanguage } = await start("", null, ["en"]);
  setLanguage("fr");
  expect(document.cookie).toMatch(/^lang=fr; path=\/;/);
});
