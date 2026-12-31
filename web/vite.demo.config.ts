import { readFileSync } from "node:fs";
import path from "node:path";
import { defineConfig, mergeConfig, type Plugin } from "vite";

import app from "./vite.config";

const base = "/kipitchat/demo/";

/** What shows while the server downloads: in the page itself, before any script. */
const start = readFileSync(path.resolve(import.meta.dirname, "src/demo/start.html"), "utf8");

/** The app's page, started by the demo, and the demo's service worker beside it. */
const demo: Plugin = {
  name: "demo",
  transformIndexHtml: {
    order: "pre",
    handler: (html) => {
      const page = html
        .replace('<div id="root"></div>', () => `<div id="root">${start}</div>`)
        .replace("/src/main.tsx", "/src/demo/main.ts")
        .replace(/\s*<link rel="manifest"[^>]*>/, "") // not to install
        .replace("<title>kipitchat</title>", '<meta name="robots" content="noindex" />\n    <title>kipitchat</title>');
      if (!page.includes("/src/demo/main.ts") || page.includes("manifest") || !page.includes("noindex") || !page.includes(start)) throw new Error("index.html isn't as the demo expects");
      return page;
    },
  },
  generateBundle() {
    this.emitFile({ type: "asset", fileName: "demo-sw.js", source: readFileSync(path.resolve(import.meta.dirname, "src/demo/sw.js"), "utf8") });
  },
};

const config = mergeConfig(app, defineConfig({ base, plugins: [demo], build: { target: "es2022", outDir: "pages/demo" } }));
config.build.rolldownOptions.input = path.resolve(import.meta.dirname, "index.html"); // not the home page
export default config;
