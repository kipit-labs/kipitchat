// Renders the home page after both Vite builds, once per language and registration state:
// dist/home.<lang>.html, and dist/home.<lang>.open.html where anyone may create an account. The server picks one
// (internal/delivery/http/home.go).
import { readFile, rm, writeFile } from "node:fs/promises";

const { render, languages } = await import("../dist-ssr/entry-server.js");
const at = (path) => new URL(`../${path}`, import.meta.url);
const template = await readFile(at("dist/home.html"), "utf8");
if (!template.includes("<!--home-->")) throw new Error("dist/home.html has no <!--home--> placeholder");

const meta = async (lang) => JSON.parse(await readFile(at(`src/locales/${lang}.json`), "utf8")).landing.meta;
const english = await meta("en");

for (const lang of languages) {
  const own = await meta(lang);
  let head = template.replace('<html lang="en">', `<html lang="${lang}">`);
  // The template's head is written in English; swap in this language's text.
  for (const key of Object.keys(english)) {
    if (!head.includes(english[key])) throw new Error(`home.html does not contain landing.meta.${key} from en.json`);
    head = head.replaceAll(english[key], own[key]);
  }
  for (const open of [false, true])
    await writeFile(at(`dist/home.${lang}${open ? ".open" : ""}.html`), head.replace("<!--home-->", () => render(lang, open)));
}
await rm(at("dist/home.html"));
await rm(at("dist-ssr"), { recursive: true });
