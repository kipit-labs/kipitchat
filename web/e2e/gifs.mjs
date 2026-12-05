// A fake KLIPY for the UI tests: its search, trending and items API under one app key, and each GIF's files, a
// 1×1 GIF of its own colour, on the same host. kipitchat's server is the only one that may call it: the tests check
// browsers never do.
// Usage: node e2e/gifs.mjs <port>
import { createServer } from "node:http";

const port = Number(process.argv[2]);
const base = `http://localhost:${port}`;
const KEY = "e2e-gif-key";

const gifs = [
  { slug: "dancing-cat", title: "Dancing cat", w: 498, h: 280, rgb: [255, 159, 28] },
  { slug: "waving-dog", title: "Waving dog", w: 400, h: 400, rgb: [46, 196, 182] },
  { slug: "party-parrot", title: "Party parrot", w: 280, h: 498, rgb: [231, 29, 54] },
  // Known by slug only, and its files are gone.
  { slug: "lost-owl", title: "Lost owl", w: 300, h: 300, rgb: [0, 0, 0], gone: true },
];

/** A 1×1 GIF of colour rgb. */
const pixel = (rgb) =>
  Buffer.from([
    ...Buffer.from("GIF89a"), 1, 0, 1, 0, 0x80, 0, 0, ...rgb, 0, 0, 0,
    0x2c, 0, 0, 0, 0, 1, 0, 1, 0, 0, 2, 2, 0x44, 1, 0, 0x3b,
  ]);

const item = (g) => {
  const file = (size, w, h) =>
    Object.fromEntries(["gif", "webp", "jpg"].map((f) => [f, { url: `${base}/media/${g.slug}/${size}.${f}`, width: w, height: h, size: 35 }]));
  return { id: 1, slug: g.slug, title: g.title, type: "gif", file: { md: file("md", g.w, g.h), sm: file("sm", Math.round(g.w / 2), Math.round(g.h / 2)) } };
};

createServer((req, res) => {
  const url = new URL(req.url, base);
  const media = /^\/media\/([a-z-]+)\/(sm|md)\.(gif|webp|jpg)$/.exec(url.pathname);
  if (media) {
    const g = gifs.find((x) => x.slug === media[1]);
    if (!g || g.gone) return res.writeHead(404).end();
    return res.writeHead(200, { "Content-Type": "image/gif" }).end(pixel(g.rgb));
  }
  const api = new RegExp(`^/api/v1/${KEY}/gifs/(trending|search|items)$`).exec(url.pathname);
  if (!api) return res.writeHead(404).end();
  const q = (url.searchParams.get("q") ?? "").toLowerCase();
  const slugs = url.searchParams.get("slugs")?.split(",");
  const found = gifs.filter((g) => (api[1] === "items" ? slugs?.includes(g.slug) : !g.gone && g.title.toLowerCase().includes(q)));
  res.writeHead(200, { "Content-Type": "application/json" }).end(JSON.stringify({ result: true, data: { data: found.map(item), has_next: false } }));
}).listen(port);
